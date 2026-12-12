"""Private gRPC host for the Kegryn Python runtime."""

from __future__ import annotations

import asyncio
import logging
import signal
import sys
from contextlib import suppress
from pathlib import Path
from threading import Lock

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from .runtime import Runtime
from .agents.composition import AgentComposer

LOGGER = logging.getLogger("kegryn.runtime.service")
TLS_DIR = Path("/run/kegryn/runtime-tls")
GRPC_PORT = 8090
RUNTIME_ADDRESS = f"runtime:{GRPC_PORT}"
SERVICE_NAME = "kegryn.runtime.RuntimeService"


class RuntimeService(runtime_pb2_grpc.RuntimeServiceServicer):
    """Implements the protobuf runtime control-plane contract."""

    def __init__(self, runtime: Runtime | None = None, composer: AgentComposer | None = None) -> None:
        self._runtime = runtime
        self._composer = composer
        self._agent_bindings: dict[str, tuple[str, bytes]] = {}
        self._lock = asyncio.Lock()
        self._sessions: dict[str, tuple[int, str, str, str, bool]] = {}

    async def _require_control_client(self, context: grpc.aio.ServicerContext) -> None:
        names = context.auth_context().get("x509_common_name", ())
        if names != [b"Kegryn Go runtime client"] and tuple(names) != (
            b"Kegryn Go runtime client",
        ):
            await context.abort(grpc.StatusCode.PERMISSION_DENIED, "control client required")

    async def StartSession(self, request, context):
        await self._require_control_client(context)
        if not all((request.session_id, request.organization_id, request.call_id,
                    request.agent_version_id, request.generation)):
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "session identity required")
        if self._runtime is None or not self._runtime.started:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "runtime not configured")
        async with self._lock:
            binding = (request.generation, request.organization_id, request.call_id,
                       request.agent_version_id, True)
            previous = self._sessions.get(request.session_id)
            if previous == binding:
                return runtime_pb2.StartSessionResponse(generation=request.generation)
            if previous is not None:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "session already fenced")
            config_binding = (
                request.organization_id, request.agent.SerializeToString(deterministic=True)
            )
            known = self._agent_bindings.get(request.agent_version_id)
            if known is not None and known != config_binding:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "agent version conflict")
            if known is None:
                if self._composer is None or not request.HasField("agent"):
                    await context.abort(grpc.StatusCode.UNAVAILABLE, "agent composition unavailable")
                try:
                    agent, pipeline = await self._composer.compose(
                        request.organization_id, request.agent_version_id, request.agent
                    )
                    try:
                        await self._runtime.load_agent(agent, pipeline)
                    except BaseException:
                        await pipeline.close()
                        raise
                except Exception:
                    await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "agent composition failed")
                self._agent_bindings[request.agent_version_id] = config_binding
            try:
                session = await self._runtime.create_session(
                    request.session_id, request.agent_version_id
                )
            except (KeyError, ValueError, RuntimeError):
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "session admission failed")
            session.context.metadata.update(
                organization_id=request.organization_id,
                call_id=request.call_id,
                session_generation=request.generation,
            )
            self._sessions[request.session_id] = binding
            return runtime_pb2.StartSessionResponse(generation=request.generation)

    async def StopSession(self, request, context):
        await self._require_control_client(context)
        if not request.session_id or not request.generation:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "session identity required")
        if self._runtime is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "runtime not configured")
        async with self._lock:
            previous = self._sessions.get(request.session_id)
            if previous is None or previous[0] != request.generation:
                await context.abort(grpc.StatusCode.FAILED_PRECONDITION, "unknown or stale session")
            if previous[4]:
                await self._runtime.close_session(request.session_id)
                self._sessions[request.session_id] = (*previous[:4], False)
            return runtime_pb2.StopSessionResponse(generation=request.generation)

    async def GetRuntimeStatus(
        self,
        request: runtime_pb2.GetRuntimeStatusRequest,
        context: grpc.aio.ServicerContext,
    ) -> runtime_pb2.GetRuntimeStatusResponse:
        del request, context
        return runtime_pb2.GetRuntimeStatusResponse(
            runtime_configured=False,
            media_bridge_configured=False,
        )


async def create_server(
    address: str, credentials: grpc.ServerCredentials, runtime: Runtime | None = None,
    composer: AgentComposer | None = None,
) -> tuple[grpc.aio.Server, int]:
    """Register the runtime and its readiness service on an mTLS listener."""
    server = grpc.aio.server(
        options=(
            ("grpc.max_receive_message_length", 1024 * 1024),
            ("grpc.max_send_message_length", 1024 * 1024),
        )
    )
    runtime_pb2_grpc.add_RuntimeServiceServicer_to_server(RuntimeService(runtime, composer), server)

    health_servicer = health.aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    await health_servicer.set(SERVICE_NAME, health_pb2.HealthCheckResponse.NOT_SERVING)
    await health_servicer.set("", health_pb2.HealthCheckResponse.NOT_SERVING)

    port = server.add_secure_port(address, credentials)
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
    server, port = await create_server(f"0.0.0.0:{GRPC_PORT}", server_credentials())

    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with suppress(NotImplementedError):
            loop.add_signal_handler(sig, stop.set)

    await server.start()
    LOGGER.info("runtime gRPC server listening on port %s", port)
    try:
        await stop.wait()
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


if __name__ == "__main__":
    main()
