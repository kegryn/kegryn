"""Private gRPC health probe without loading the voice processing stack."""

import asyncio
import os
import socket
import threading
from collections.abc import Iterator
from contextlib import contextmanager

import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc

from .interceptors import bearer

CONTROL_HOST = "172.30.7.2"
GRPC_PORT = 8090
SERVICE_NAME = "kegryn.runtime.RuntimeService"


def private_address() -> str:
    # A UDP route lookup selects this replica's private interface without sending data.
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as route:
        route.connect((CONTROL_HOST, 8091))
        host = route.getsockname()[0]
    if not host.startswith("172.30.7."):
        raise RuntimeError("private runtime network unavailable")
    return f"{host}:{GRPC_PORT}"


@contextmanager
def watchdog(timeout: float = 60) -> Iterator[None]:
    """Let Compose replace a wedged process independently of upstream health."""
    loop = asyncio.get_running_loop()
    stopped = threading.Event()
    acknowledged = threading.Event()

    def check() -> None:
        while not stopped.wait(min(5, timeout)):
            acknowledged.clear()
            if stopped.is_set():
                return
            loop.call_soon_threadsafe(acknowledged.set)
            if not acknowledged.wait(timeout) and not stopped.is_set():
                os.write(2, b"Runtime event loop unresponsive, restarting worker\n")
                os._exit(1)

    thread = threading.Thread(target=check, daemon=True, name="runtime-watchdog")
    thread.start()
    try:
        yield
    finally:
        stopped.set()
        acknowledged.set()
        thread.join()


def probe() -> None:
    metadata = (("authorization", bearer(os.environ["RUNTIME_TOKEN"])),)
    with grpc.insecure_channel(
        private_address(),
        options=(("grpc.enable_http_proxy", 0),),
    ) as channel:
        health_stub = health_pb2_grpc.HealthStub(channel)
        response = health_stub.Check(
            health_pb2.HealthCheckRequest(service=SERVICE_NAME), timeout=2, metadata=metadata
        )
        if response.status != health_pb2.HealthCheckResponse.SERVING:
            raise SystemExit("runtime is not ready")


if __name__ == "__main__":
    probe()
