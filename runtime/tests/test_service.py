"""Tests for the runtime gRPC service contract."""

import asyncio
import sys

import grpc
import pytest
from grpc_health.v1 import health, health_pb2, health_pb2_grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc
from runtime.bridge import service
from runtime.bridge.service import RuntimeService


async def assert_runtime_status_is_available() -> None:
    token = "a" * 64
    server, port = await service.create_server("127.0.0.1:0", token)
    metadata = (("authorization", f"Bearer {token}"),)
    assert port > 0

    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            stub = runtime_pb2_grpc.RuntimeServiceStub(channel)
            response = await stub.GetRuntimeStatus(
                runtime_pb2.GetRuntimeStatusRequest(),
                timeout=2,
                metadata=metadata,
            )
            health_stub = health_pb2_grpc.HealthStub(channel)
            with pytest.raises(grpc.aio.AioRpcError) as rejected:
                await health_stub.Check(
                    health_pb2.HealthCheckRequest(service=service.SERVICE_NAME), timeout=2
                )
            assert rejected.value.code() == grpc.StatusCode.UNAUTHENTICATED
            health_response = await health_stub.Check(
                health_pb2.HealthCheckRequest(service=service.SERVICE_NAME),
                timeout=2,
                metadata=metadata,
            )
        assert response.runtime_configured is False
        assert response.media_bridge_configured is False
        assert health_response.status == health_pb2.HealthCheckResponse.NOT_SERVING
    finally:
        await server.stop(grace=0)


def test_runtime_status_is_available_over_grpc() -> None:
    asyncio.run(assert_runtime_status_is_available())


def test_runtime_status_is_available_over_grpc_with_uvloop() -> None:
    uvloop = pytest.importorskip("uvloop")

    async def scenario() -> None:
        assert isinstance(asyncio.get_running_loop(), uvloop.Loop)
        await assert_runtime_status_is_available()

    uvloop.run(scenario())


@pytest.mark.skipif(sys.platform == "win32", reason="uvloop is POSIX only")
def test_main_runs_service_on_a_uvloop_loop(monkeypatch: pytest.MonkeyPatch) -> None:
    uvloop = pytest.importorskip("uvloop")
    observed: list[type[asyncio.AbstractEventLoop]] = []

    async def fake_serve() -> None:
        observed.append(type(asyncio.get_running_loop()))

    monkeypatch.setattr(service, "serve", fake_serve)
    service.main()

    assert observed == [uvloop.Loop]


def test_unverified_control_blocks_admission_and_preserves_teardown() -> None:
    from types import SimpleNamespace
    from unittest.mock import AsyncMock

    class Abort(Exception):
        pass

    class Context:
        async def abort(self, code, message):
            assert code == grpc.StatusCode.UNAVAILABLE
            raise Abort(message)

    async def scenario():
        runtime = SimpleNamespace(
            started=True, metrics=service.MetricRegistry(), close_session=AsyncMock()
        )
        worker = RuntimeService(
            runtime,
            SimpleNamespace(providers={}),
            object(),
            "relay",
            SimpleNamespace(instance_id="boot"),
        )
        worker._health = health.aio.HealthServicer()
        await worker.update_health()
        check = health_pb2.HealthCheckRequest(service=service.SERVICE_NAME)
        assert (
            await worker._health.Check(check, None)
        ).status == health_pb2.HealthCheckResponse.NOT_SERVING
        with pytest.raises(Abort, match="worker control disconnected"):
            await worker.StartSession(
                runtime_pb2.StartSessionRequest(
                    session_id="new",
                    instance_id="boot",
                    organization_id="org",
                    agent_id="agent",
                    call_id="call",
                    generation=1,
                    relay_port=2000,
                ),
                Context(),
            )
        assert not worker._sessions
        leg = AsyncMock()
        worker._sessions["existing"] = service.Admission(1, b"", 2000, leg)
        await worker.StopSession(
            runtime_pb2.StopSessionRequest(session_id="existing", generation=1), Context()
        )
        leg.close.assert_awaited_once()
        runtime.close_session.assert_awaited_once_with("existing")
        expiry = worker._expiry["existing"]
        await worker.close()
        assert expiry.cancelled()
        assert not worker._stopped and not worker._expiry

    asyncio.run(scenario())


def test_concurrent_admission_and_drain(monkeypatch):
    from types import SimpleNamespace
    from unittest.mock import AsyncMock, Mock

    class Rejected(Exception):
        pass

    async def abort(code, message):
        raise Rejected(code, message)

    async def scenario():
        context = SimpleNamespace(
            abort=abort,
        )
        entered = asyncio.Event()
        release = asyncio.Event()

        async def compose(org, agent, config):
            if agent == "slow":
                entered.set()
                await release.wait()
            return object(), AsyncMock()

        runtime = SimpleNamespace(
            started=True,
            metrics=service.MetricRegistry(),
            create_session=AsyncMock(
                return_value=SimpleNamespace(context=SimpleNamespace(metadata={}))
            ),
            set_audio_output=AsyncMock(),
            close_session=AsyncMock(),
        )
        composer = SimpleNamespace(providers={}, compose=AsyncMock(side_effect=compose))
        worker = RuntimeService(
            runtime,
            composer,
            object(),
            "relay",
            SimpleNamespace(instance_id="boot", renew=AsyncMock()),
            max_sessions=2,
        )
        worker._connected = True
        leg = Mock(local_host="127.0.0.1", open=AsyncMock(return_value=5555), close=AsyncMock())
        leg.last_packet = asyncio.get_running_loop().time()
        leg.task = asyncio.Future()
        monkeypatch.setattr(service, "MediaLeg", Mock(return_value=leg))

        def start(sid):
            return worker.StartSession(
                runtime_pb2.StartSessionRequest(
                    session_id=sid,
                    instance_id="boot",
                    organization_id="org",
                    agent_id=sid,
                    call_id=sid,
                    generation=1,
                    relay_port=2000,
                    agent=runtime_pb2.AgentConfiguration(),
                ),
                context,
            )

        def stop(sid):
            return worker.StopSession(
                runtime_pb2.StopSessionRequest(session_id=sid, generation=1), context
            )

        worker._capacity.sample(0.92, 0, 0)
        assert worker._status().admission_paused and worker._status().cpu_percent == 92
        with pytest.raises(Rejected) as rejected:
            await start("busy")
        assert rejected.value.args[0] == grpc.StatusCode.RESOURCE_EXHAUSTED
        composer.compose.assert_not_awaited()
        for _ in range(3):
            worker._capacity.sample(0.5, 0, 0)
        cancelled = asyncio.create_task(start("slow"))
        await entered.wait()
        cancelled.cancel()
        with pytest.raises(asyncio.CancelledError):
            await cancelled
        leg.close.assert_awaited_once()
        assert worker._status().pending_sessions == 0
        entered.clear()
        slow = asyncio.create_task(start("slow"))
        await entered.wait()
        duplicate = asyncio.create_task(start("slow"))
        results = await asyncio.gather(*(start(str(i)) for i in range(20)), return_exceptions=True)
        assert sum(isinstance(r, runtime_pb2.StartSessionResponse) for r in results) == 1
        assert (
            sum(
                isinstance(r, Rejected) and r.args[0] == grpc.StatusCode.RESOURCE_EXHAUSTED
                for r in results
            )
            == 19
        )
        assert worker._status().pending_sessions == worker._status().active_sessions == 1
        winner = next(
            i for i, r in enumerate(results) if isinstance(r, runtime_pb2.StartSessionResponse)
        )
        closing = asyncio.Event()
        cleaned = asyncio.Event()

        async def close_media():
            closing.set()
            await cleaned.wait()

        leg.close.side_effect = close_media
        stopping = asyncio.create_task(stop(str(winner)))
        await closing.wait()
        stopping.cancel()
        with pytest.raises(asyncio.CancelledError):
            await stopping
        with pytest.raises(Rejected, match="worker at capacity"):
            await start("early")
        cleaned.set()
        await stop(str(winner))
        draining = asyncio.create_task(worker.drain(3))
        await asyncio.sleep(0)
        assert not draining.done()
        with pytest.raises(Rejected, match="worker draining"):
            await start("late")
        release.set()
        assert await slow == await duplicate
        assert composer.compose.await_count == 3
        assert not draining.done()
        await stop("slow")
        await stop("slow")
        await draining
        assert worker._status().active_sessions == worker._status().pending_sessions == 0
        assert runtime.close_session.await_count == 2

    asyncio.run(asyncio.wait_for(scenario(), 2))


def test_media_waits_for_committed_activation_and_stops_on_fence():
    from unittest.mock import AsyncMock, Mock

    async def scenario():
        loop = asyncio.get_running_loop()
        runtime = Mock(close_session=AsyncMock())
        control = Mock(instance_id="boot")
        worker = RuntimeService(runtime, control=control)
        leg = Mock(task=loop.create_future(), last_packet=loop.time(), close=AsyncMock())
        admission = service.Admission(7, b"", 5000, leg)
        worker._sessions["call"] = admission

        def rejection(code):
            return grpc.aio.AioRpcError(code, grpc.aio.Metadata(), grpc.aio.Metadata())

        confirmed = asyncio.Event()

        def confirm(deadline):
            if deadline:
                assert control.renew.await_count == 3
                assert loop.time() < deadline <= loop.time() + 25
                confirmed.set()

        leg.confirm_lease.side_effect = confirm
        control.renew = AsyncMock(
            side_effect=[
                rejection(grpc.StatusCode.ABORTED),
                rejection(grpc.StatusCode.UNAVAILABLE),
                None,
            ]
        )
        admission.monitor = asyncio.create_task(worker._watch("call", "boot", admission))
        await asyncio.wait_for(confirmed.wait(), 2)
        leg.task.set_result(None)
        await admission.monitor
        leg.confirm_lease.assert_called_with(0)
        runtime.close_session.assert_awaited_once_with("call")

        leg.task = loop.create_future()
        leg.confirm_lease.reset_mock()
        control.renew = AsyncMock(side_effect=rejection(grpc.StatusCode.FAILED_PRECONDITION))
        expired = service.Admission(8, b"", 5001, leg)
        worker._sessions["expired"] = expired
        await worker._watch("expired", "boot", expired)
        leg.confirm_lease.assert_called_once_with(0)
        control.renew.assert_awaited_once_with("expired", "boot", 8)
        assert not worker._sessions

    asyncio.run(scenario())


def test_watchdog_replaces_wedged_event_loop():
    import subprocess

    result = subprocess.run(
        [
            sys.executable,
            "-c",
            """
import asyncio
import time
from runtime.bridge.health import watchdog

async def run():
    with watchdog(timeout=.1):
        time.sleep(3)

asyncio.run(run())
""",
        ],
        timeout=10,
        capture_output=True,
    )
    assert result.returncode == 1
    assert b"event loop unresponsive" in result.stderr


def test_watchdog_stops_with_healthy_loop():
    from runtime.bridge.health import watchdog

    async def run():
        with watchdog(timeout=2):
            await asyncio.sleep(0)

    asyncio.run(run())
