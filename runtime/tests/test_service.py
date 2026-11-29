"""Tests for the runtime gRPC service contract."""

import asyncio

import grpc
import pytest

from kegryn.runtime import runtime_pb2, runtime_pb2_grpc
from runtime.service import RuntimeService


async def assert_runtime_status_is_available() -> None:
    server = grpc.aio.server()
    runtime_pb2_grpc.add_RuntimeServiceServicer_to_server(RuntimeService(), server)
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
        assert response.runtime_configured is False
        assert response.media_bridge_configured is False
    finally:
        await server.stop(grace=0)


def test_runtime_status_is_available_over_grpc() -> None:
    asyncio.run(assert_runtime_status_is_available())


def test_runtime_status_is_available_over_grpc_with_uvloop() -> None:
    uvloop = pytest.importorskip("uvloop")
    original_policy = asyncio.get_event_loop_policy()

    async def scenario() -> None:
        assert isinstance(asyncio.get_running_loop(), uvloop.Loop)
        await assert_runtime_status_is_available()

    try:
        uvloop.install()
        asyncio.run(scenario())
    finally:
        asyncio.set_event_loop_policy(original_policy)
