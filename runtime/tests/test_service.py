"""Tests for the runtime gRPC service contract."""

import asyncio

import grpc

from kegryn.runtime.v1 import runtime_pb2, runtime_pb2_grpc
from runtime.service import RuntimeService


def test_runtime_status_is_available_over_grpc() -> None:
    async def scenario() -> None:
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
            assert response.version == "0.1.0"
        finally:
            await server.stop(grace=0)

    asyncio.run(scenario())
