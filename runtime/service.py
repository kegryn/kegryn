"""Private gRPC host for the Kegryn Python runtime."""

from __future__ import annotations

import asyncio
import logging
import signal
import sys
from contextlib import suppress

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

LOGGER = logging.getLogger("kegryn.runtime.service")
GRPC_PORT = 8090
SERVICE_NAME = "kegryn.runtime.RuntimeService"


class RuntimeService(runtime_pb2_grpc.RuntimeServiceServicer):
    """Implements the protobuf runtime control-plane contract."""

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


async def serve() -> None:
    """Run the gRPC server until SIGINT/SIGTERM and shut down cleanly."""
    server = grpc.aio.server(
        options=(
            ("grpc.max_receive_message_length", 1024 * 1024),
            ("grpc.max_send_message_length", 1024 * 1024),
        )
    )
    runtime_pb2_grpc.add_RuntimeServiceServicer_to_server(RuntimeService(), server)

    health_servicer = health.aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    await health_servicer.set(SERVICE_NAME, health_pb2.HealthCheckResponse.NOT_SERVING)
    await health_servicer.set("", health_pb2.HealthCheckResponse.NOT_SERVING)

    bound_port = server.add_insecure_port(f"0.0.0.0:{GRPC_PORT}")
    if bound_port != GRPC_PORT:
        raise RuntimeError(f"failed to bind runtime gRPC port {GRPC_PORT}")

    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with suppress(NotImplementedError):
            loop.add_signal_handler(sig, stop.set)

    await server.start()
    LOGGER.info("runtime gRPC server listening on port %s", GRPC_PORT)
    try:
        await stop.wait()
    finally:
        await health_servicer.set("", health_pb2.HealthCheckResponse.NOT_SERVING)
        await health_servicer.set(SERVICE_NAME, health_pb2.HealthCheckResponse.NOT_SERVING)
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
