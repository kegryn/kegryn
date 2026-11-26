"""HTTP bootstrap transport tests."""

import asyncio
import json

from runtime.service import RuntimeHTTPServer


async def request(
    server: RuntimeHTTPServer,
    method: str,
    path: str,
) -> tuple[int, dict[str, object]]:
    await server.start()
    assert server._server is not None
    port = server._server.sockets[0].getsockname()[1]
    reader, writer = await asyncio.open_connection("127.0.0.1", port)
    request_line = f"{method} {path} HTTP/1.1\r\n"
    writer.write(f"{request_line}Host: localhost\r\nConnection: close\r\n\r\n".encode())
    await writer.drain()
    response = await reader.read()
    writer.close()
    await writer.wait_closed()
    response_parts = response.split(b"\r\n\r\n", 1)
    status_line = response_parts[0].split(b"\r\n", 1)[0]
    body = response_parts[1]
    status = int(status_line.split()[1])
    return status, json.loads(body)


def test_health_endpoint_reports_process_liveness() -> None:
    async def scenario() -> None:
        server = RuntimeHTTPServer("127.0.0.1", 0)
        try:
            status, payload = await request(server, "GET", "/healthz")
            assert status == 200
            assert payload == {"status": "ok"}
        finally:
            await server.close()

    asyncio.run(scenario())


def test_readiness_does_not_claim_unconfigured_runtime_is_ready() -> None:
    async def scenario() -> None:
        server = RuntimeHTTPServer("127.0.0.1", 0)
        try:
            status, payload = await request(server, "GET", "/readyz")
            assert status == 503
            assert payload == {"status": "not_ready", "runtime_configured": False}
        finally:
            await server.close()

    asyncio.run(scenario())


def test_unknown_routes_and_non_get_methods_are_rejected() -> None:
    async def scenario() -> None:
        server = RuntimeHTTPServer("127.0.0.1", 0)
        try:
            status, payload = await request(server, "GET", "/not-found")
            assert status == 404
            assert payload == {"error": "not found"}

            status, payload = await request(server, "POST", "/healthz")
            assert status == 405
            assert payload == {"error": "method not allowed"}
        finally:
            await server.close()

    asyncio.run(scenario())
