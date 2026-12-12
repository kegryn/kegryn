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
    server = grpc.aio.server()
    runtime_pb2_grpc.add_RuntimeServiceServicer_to_server(RuntimeService(), server)
    health_servicer = health.aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    await health_servicer.set(
        service.SERVICE_NAME,
        health_pb2.HealthCheckResponse.NOT_SERVING,
    )
    port = server.add_insecure_port("127.0.0.1:0")
    assert port > 0

    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            stub = runtime_pb2_grpc.RuntimeServiceStub(channel)
            response = await stub.GetRuntimeStatus(
                runtime_pb2.GetRuntimeStatusRequest(),
                timeout=2,
            )
            health_stub = health_pb2_grpc.HealthStub(channel)
            health_response = await health_stub.Check(
                health_pb2.HealthCheckRequest(service=service.SERVICE_NAME),
                timeout=2,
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
