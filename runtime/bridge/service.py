"""Private gRPC host for the Kegryn Python runtime."""

from __future__ import annotations

import asyncio
import hashlib
import logging
import os
import random
import signal
import sys
from contextlib import AsyncExitStack, suppress
from dataclasses import dataclass
from pathlib import Path
from threading import Lock
from uuid import uuid4
from weakref import WeakValueDictionary

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from ..adapters.verification import CredentialRejected, ModelUnavailable, Selections
from ..agent import AgentComposer
from ..audio.rtp import MediaLeg
from ..audio.streaming import AudioInput
from ..bootstrap import build
from ..registry import DEFAULT_PROVIDERS
from ..runtime import Runtime
from ..telemetry.export import export
from ..telemetry.metrics import MetricRegistry
from ..telemetry.rpc import RuntimeInterceptor
from .client import PROTOCOL_VERSION, BridgeError, ControlPlaneClient

LOGGER = logging.getLogger("kegryn.runtime.service")
TLS_DIR = Path("/run/kegryn/runtime-tls")
GRPC_PORT = 8090
RUNTIME_ADDRESS = f"runtime:{GRPC_PORT}"
SERVICE_NAME = "kegryn.runtime.RuntimeService"


@dataclass
class Admission:
    generation: int
    digest: bytes
    port: int
    leg: MediaLeg | None
    monitor: asyncio.Task[None] | None = None
    closing: asyncio.Task[None] | None = None


class RuntimeService(runtime_pb2_grpc.RuntimeServiceServicer):
    def __init__(
        self,
        runtime: Runtime | None = None,
        composer: AgentComposer | None = None,
        source: AudioInput | None = None,
        relay: str = "",
        control: ControlPlaneClient | None = None,
        *,
        max_sessions: int = 32,
    ) -> None:
        self._runtime = runtime
        self.instance_id = control.instance_id if control is not None else str(uuid4())
        self._composer = composer
        self._providers = composer.providers if composer is not None else DEFAULT_PROVIDERS
        self._checks = asyncio.Semaphore(8)
        self._source = source
        self._relay = relay
        self._control = control
        self._connected = False
        self._monitor: asyncio.Task[None] | None = None
        if not 1 <= max_sessions <= 0xFFFFFFFF:
            raise ValueError("RUNTIME_MAX_SESSIONS must be a positive uint32")
        self._max_sessions = max_sessions
        self._locks: WeakValueDictionary[str, asyncio.Lock] = WeakValueDictionary()
        self._pending: set[str] = set()
        self._stopped: dict[str, int] = {}
        self._sessions: dict[str, Admission] = {}
        self._draining = False
        self._idle = asyncio.Event()
        self._idle.set()
        self._health: health.aio.HealthServicer | None = None

    def _session_lock(self, sid: str) -> asyncio.Lock:
        # Holders and waiters keep the lock alive until the last operation finishes.
        return self._locks.setdefault(sid, asyncio.Lock())

    def _check_idle(self) -> None:
        if not self._pending and not self._sessions:
            self._idle.set()

    async def drain(self, seconds: float) -> None:
        """Reject new assignments while keeping stop and lease RPCs available."""
        self._draining = True
        await self.update_health()
        try:
            async with asyncio.timeout(seconds):
                await self._idle.wait()
        except TimeoutError:
            LOGGER.warning("runtime drain deadline reached")

    def _status(self) -> runtime_pb2.GetRuntimeStatusResponse:
        return runtime_pb2.GetRuntimeStatusResponse(
            instance_id=self.instance_id,
            draining=self._draining,
            runtime_configured=bool(
                self._runtime and self._runtime.started and self._composer is not None
            ),
            media_bridge_configured=bool(self._source and self._relay and self._control),
            control_plane_connected=self._connected,
            protocol_version=PROTOCOL_VERSION,
            active_sessions=len(self._sessions),
            pending_sessions=len(self._pending),
            max_sessions=self._max_sessions,
        )

    def _ready(self) -> bool:
        status = self._status()
        return (
            status.runtime_configured
            and status.media_bridge_configured
            and status.control_plane_connected
            and not status.draining
        )

    async def update_health(self) -> None:
        if self._health:
            state = health_pb2.HealthCheckResponse
            for name in (SERVICE_NAME, ""):
                await self._health.set(name, state.SERVING if self._ready() else state.NOT_SERVING)

    async def _monitor_control(self) -> None:
        assert self._control
        delay = 0.25
        try:
            while True:
                try:
                    async with asyncio.timeout(6):
                        await self._control.check()
                except (grpc.aio.AioRpcError, BridgeError, TimeoutError) as error:
                    if self._connected or delay == 0.25:
                        reason = (
                            error.code().name
                            if isinstance(error, grpc.aio.AioRpcError)
                            else type(error).__name__
                        )
                        LOGGER.warning("Control plane unavailable (%s)", reason)
                    self._connected = False
                    await self.update_health()
                    await asyncio.sleep(random.uniform(delay / 2, delay))
                    delay = min(delay * 2, 5.0)
                else:
                    if not self._connected:
                        LOGGER.info("Control plane verified")
                    self._connected = True
                    await self.update_health()
                    delay = 0.25
                    await asyncio.sleep(3)
        finally:
            self._connected = False
            await self.update_health()

    async def _watch(self, sid: str, instance: str, admission: Admission) -> None:
        assert self._control and admission.leg
        leg = admission.leg
        loop = asyncio.get_running_loop()
        # Leave five seconds of margin on the 30-second database lease.
        # Measure from dispatch so a delayed reply cannot extend local authority.
        deadline = loop.time() + 25
        delay = 0.1
        try:
            while loop.time() < deadline:
                if leg.task.done() or loop.time() - leg.last_packet > 30:
                    break
                sent = loop.time()
                try:
                    async with asyncio.timeout_at(deadline):
                        await self._control.renew(sid, instance, admission.generation)
                except TimeoutError:
                    break
                except grpc.aio.AioRpcError as error:
                    if error.code() not in (
                        grpc.StatusCode.ABORTED,
                        grpc.StatusCode.UNAVAILABLE,
                        grpc.StatusCode.DEADLINE_EXCEEDED,
                    ):
                        break
                    await asyncio.sleep(min(delay, max(0, deadline - loop.time())))
                    delay = min(2.0, delay * 2)
                    continue
                if loop.time() >= deadline:
                    break
                deadline = sent + 25
                leg.confirm_lease(deadline)
                delay = 0.1
                # Spread renewals across workers while still noticing failed media.
                next_renewal = sent + random.uniform(4, 5)
                await asyncio.wait({leg.task}, timeout=max(0, next_renewal - loop.time()))
        finally:
            leg.confirm_lease(0)
            if not admission.closing:
                async with self._session_lock(sid):
                    await self._stop(sid, admission)

    async def _stop(self, sid: str, admission: Admission) -> None:
        if admission.closing is None:
            if admission.monitor and admission.monitor is not asyncio.current_task():
                admission.monitor.cancel()
            admission.closing = asyncio.create_task(self._release(sid, admission))
        # A lost StopSession response must not cancel cleanup or free the slot early.
        await asyncio.shield(admission.closing)

    async def _release(self, sid: str, admission: Admission) -> None:
        assert self._runtime and admission.leg
        try:
            try:
                await admission.leg.close()
            finally:
                await self._runtime.close_session(sid)
        finally:
            del self._sessions[sid]
            self._check_idle()
            # Fence delayed starts and acknowledge repeated stops without retaining media.
            self._stopped[sid] = admission.generation
            asyncio.get_running_loop().call_later(300, self._stopped.pop, sid, None)

    async def close(self) -> None:
        self._draining = True
        if self._monitor:
            self._monitor.cancel()
            await asyncio.gather(self._monitor, return_exceptions=True)
            self._monitor = None

        async def finish(sid: str) -> None:
            async with self._session_lock(sid):
                if admission := self._sessions.get(sid):
                    await self._stop(sid, admission)

        await asyncio.gather(*(finish(sid) for sid in self._pending | self._sessions.keys()))

    async def _require_control_client(self, context: grpc.aio.ServicerContext) -> None:
        names = context.auth_context().get("x509_common_name", ())
        if tuple(names) != (b"Kegryn Go runtime client",):
            await context.abort(grpc.StatusCode.PERMISSION_DENIED, "control client required")

    async def ListProviders(self, request, context):
        await self._require_control_client(context)
        return runtime_pb2.ListProvidersResponse(
            providers=[
                runtime_pb2.Provider(
                    name=name,
                    roles=provider.roles,
                    credential_verification=provider.verify is not None,
                    model_validation=provider.verify is not None and provider.validates_models,
                )
                for name, provider in sorted(self._providers.items())
            ]
        )

    async def VerifyCredential(self, request, context):
        await self._require_control_client(context)
        return await self._verify(request.provider, request.credential, (), context)

    async def ValidateModel(self, request, context):
        await self._require_control_client(context)
        if not request.models:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "models required")
        models = tuple((item.role, item.model) for item in request.models)
        return await self._verify(request.provider, request.credential, models, context)

    async def _verify(
        self, name: str, key: str, models: Selections, context: grpc.aio.ServicerContext
    ) -> runtime_pb2.VerificationResponse:
        response = runtime_pb2.VerificationResponse
        provider = self._providers.get(name)
        if (
            provider is None
            or provider.verify is None
            or (models and not provider.validates_models)
        ):
            return response(result=response.RESULT_UNSUPPORTED)
        if not key or len(key) > 8192 or not key.isascii() or not key.isprintable():
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "invalid credential")
        if any(
            role not in provider.roles or not model.strip() or len(model) > 255
            for role, model in models
        ):
            return response(result=response.RESULT_MODEL_UNAVAILABLE)
        try:
            async with asyncio.timeout(10), self._checks:
                await provider.verify(key, models)
        except CredentialRejected:
            return response(result=response.RESULT_CREDENTIAL_REJECTED)
        except ModelUnavailable:
            return response(result=response.RESULT_MODEL_UNAVAILABLE)
        except Exception:
            # Never expose provider exceptions or mistake outages for rejected keys.
            await context.abort(grpc.StatusCode.UNAVAILABLE, "provider verification unavailable")
        return response(result=response.RESULT_VERIFIED)

    async def StartSession(self, request, context):
        await self._require_control_client(context)
        if not all(
            (
                request.session_id,
                request.organization_id,
                request.call_id,
                request.agent_id,
                request.generation,
            )
        ):
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "session identity required")
        if self._runtime is None or not self._runtime.started:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "runtime not configured")
        sid = request.session_id
        async with self._session_lock(sid):
            if not self._source or not self._relay or not self._control:
                await context.abort(grpc.StatusCode.UNAVAILABLE, "media unavailable")
            if request.instance_id != self.instance_id or not 1024 <= request.relay_port <= 65535:
                await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "invalid media assignment")
            digest = hashlib.sha256(request.SerializeToString(deterministic=True)).digest()
            if sid in self._stopped:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "session fenced")
            previous = self._sessions.get(sid)
            if previous:
                if previous.digest != digest or previous.closing or not previous.leg:
                    await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "session fenced")
                return runtime_pb2.StartSessionResponse(
                    generation=request.generation,
                    local_port=previous.port,
                    media_host=previous.leg.local_host,
                )
            if self._draining:
                await context.abort(grpc.StatusCode.UNAVAILABLE, "worker draining")
            if not self._ready():
                await context.abort(grpc.StatusCode.UNAVAILABLE, "worker control disconnected")
            if not request.HasField("agent"):
                await context.abort(grpc.StatusCode.UNAVAILABLE, "agent composition unavailable")
            # A single event loop owns both registries. No await between check and reservation.
            if len(self._pending) + len(self._sessions) >= self._max_sessions:
                await context.abort(grpc.StatusCode.RESOURCE_EXHAUSTED, "worker at capacity")
            self._pending.add(sid)
            self._idle.clear()
            try:
                return await self._start(request, context, digest)
            finally:
                self._pending.discard(sid)
                self._check_idle()

    async def _start(self, request, context, digest: bytes):
        sid = request.session_id
        async with AsyncExitStack() as rollback:
            leg = MediaLeg(sid, self._source, self._runtime.metrics)
            port = await leg.open(self._relay, request.relay_port)
            rollback.push_async_callback(leg.close)
            # A saved agent can change while another call is still using it.
            try:
                agent, pipeline = await self._composer.compose(
                    request.organization_id, request.agent_id, request.agent
                )
                try:
                    session = await self._runtime.create_session(
                        sid, request.agent_id, composed=(agent, pipeline)
                    )
                except BaseException:
                    await pipeline.close()
                    raise
            except Exception:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "agent composition failed")
            rollback.push_async_callback(self._runtime.close_session, sid)
            session.context.metadata.update(
                organization_id=request.organization_id,
                call_id=request.call_id,
                session_generation=request.generation,
            )
            await self._runtime.set_audio_output(
                sid, leg.output, flush=leg.flush, finish=leg.finish
            )
            admission = Admission(request.generation, digest, port, leg)
            self._sessions[sid] = admission
            admission.monitor = asyncio.create_task(
                self._watch(sid, request.instance_id, admission)
            )
            rollback.pop_all()
        return runtime_pb2.StartSessionResponse(
            generation=request.generation, local_port=port, media_host=leg.local_host
        )

    async def StopSession(self, request, context):
        await self._require_control_client(context)
        if not request.session_id or not request.generation:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "session identity required")
        if self._runtime is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "runtime not configured")
        async with self._session_lock(request.session_id):
            if self._stopped.get(request.session_id) == request.generation:
                return runtime_pb2.StopSessionResponse(generation=request.generation)
            previous = self._sessions.get(request.session_id)
            if previous is None or previous.generation != request.generation:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "unknown or stale session")
            await self._stop(request.session_id, previous)
            return runtime_pb2.StopSessionResponse(generation=request.generation)

    async def GetRuntimeStatus(
        self,
        request: runtime_pb2.GetRuntimeStatusRequest,
        context: grpc.aio.ServicerContext,
    ) -> runtime_pb2.GetRuntimeStatusResponse:
        del request, context
        return self._status()


async def create_server(
    address: str,
    credentials: grpc.ServerCredentials,
    runtime: Runtime | None = None,
    composer: AgentComposer | None = None,
    servicer: RuntimeService | None = None,
    metrics: MetricRegistry | None = None,
) -> tuple[grpc.aio.Server, int]:
    """Register the runtime and its readiness service on an mTLS listener."""
    servicer = servicer or RuntimeService(runtime, composer)
    server = grpc.aio.server(
        interceptors=[
            RuntimeInterceptor(metrics or (runtime.metrics if runtime else MetricRegistry()))
        ],
        options=(
            # Periodically re-handshake so long-lived clients pick up renewed certificates.
            ("grpc.max_connection_age_ms", 3_600_000),
            ("grpc.max_connection_age_grace_ms", 15_000),
            ("grpc.max_receive_message_length", 1024 * 1024),
            ("grpc.max_send_message_length", 1024 * 1024),
        ),
    )
    runtime_pb2_grpc.add_RuntimeServiceServicer_to_server(servicer, server)

    health_servicer = health.aio.HealthServicer()
    servicer._health = health_servicer
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    await servicer.update_health()
    port = server.add_secure_port(address, credentials)
    if servicer._control:
        servicer._monitor = asyncio.create_task(servicer._monitor_control(), name="control-health")
    return server, port


def server_credentials(
    ca_file: Path = TLS_DIR / "ca.crt",
    cert_file: Path = TLS_DIR / "server.pem",
    key_file: Path = TLS_DIR / "server.pem",
) -> grpc.ServerCredentials:
    def read_material() -> tuple[bytes, bytes, bytes]:
        cert = cert_file.read_bytes()
        key = cert if key_file == cert_file else key_file.read_bytes()
        return ca_file.read_bytes(), cert, key

    current = read_material()
    lock = Lock()

    def fetch_configuration() -> grpc.ServerCertificateConfiguration | None:
        nonlocal current
        with lock:
            try:
                material = read_material()
            except OSError:
                LOGGER.exception("Failed to read renewed runtime TLS credentials")
                return None
            if material == current:
                return None
            ca, cert, key = material
            updated = grpc.ssl_server_certificate_configuration([(key, cert)], ca)
            current = material
            return updated

    ca, cert, key = current
    return grpc.dynamic_ssl_server_credentials(
        grpc.ssl_server_certificate_configuration([(key, cert)], ca),
        fetch_configuration,
        require_client_authentication=True,
    )


async def serve() -> None:
    """Run the gRPC server until SIGINT/SIGTERM and shut down cleanly."""
    async with AsyncExitStack() as stack:
        metrics = MetricRegistry()
        await stack.enter_async_context(export(metrics))
        if os.getenv("SILERO_VAD_MODEL") and os.getenv("RTPENGINE_MEDIA_HOST"):
            identity = str(TLS_DIR / "control-client.pem")
            control = await stack.enter_async_context(
                ControlPlaneClient(
                    "server:8091",
                    client_certificate=identity,
                    client_key=identity,
                    server_ca=str(TLS_DIR / "ca.crt"),
                )
            )
            runtime, composer, source = build(control, stack, metrics)
            await stack.enter_async_context(runtime)
            service = RuntimeService(
                runtime,
                composer,
                source,
                os.environ["RTPENGINE_MEDIA_HOST"],
                control,
                max_sessions=int(os.environ.get("RUNTIME_MAX_SESSIONS", "32")),
            )
            stack.push_async_callback(service.close)
        else:
            service = RuntimeService()
        server, port = await create_server(
            f"0.0.0.0:{GRPC_PORT}", server_credentials(), servicer=service, metrics=metrics
        )
        await run_server(server, port, service)


async def run_server(
    server: grpc.aio.Server, port: int, service: RuntimeService | None = None
) -> None:
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with suppress(NotImplementedError):
            loop.add_signal_handler(sig, stop.set)

    await server.start()
    LOGGER.info("runtime gRPC server listening on port %s", port)
    try:
        await stop.wait()
        if service:
            await service.drain(60)
    finally:
        await server.stop(grace=10)
        await server.wait_for_termination()


def main() -> None:
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )

    if sys.platform != "win32":
        import uvloop

        uvloop.run(serve())
    else:
        asyncio.run(serve())


def probe() -> None:
    ca = (TLS_DIR / "ca.crt").read_bytes()
    identity = (TLS_DIR / "probe.pem").read_bytes()
    credentials = grpc.ssl_channel_credentials(
        root_certificates=ca,
        certificate_chain=identity,
        private_key=identity,
    )
    with grpc.secure_channel(
        RUNTIME_ADDRESS,
        credentials,
        options=(("grpc.enable_http_proxy", 0),),
    ) as channel:
        health_stub = health_pb2_grpc.HealthStub(channel)
        response = health_stub.Check(health_pb2.HealthCheckRequest(service=SERVICE_NAME), timeout=2)
        if response.status != health_pb2.HealthCheckResponse.SERVING:
            raise SystemExit("runtime is not ready")


if __name__ == "__main__":
    if sys.argv[1:] == ["--probe"]:
        probe()
    else:
        main()
