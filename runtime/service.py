"""Private HTTP host for the Kegryn Python runtime process."""

from __future__ import annotations

import asyncio
import json
import logging
import os
import signal
from collections.abc import Awaitable, Callable
from contextlib import suppress

LOGGER = logging.getLogger("kegryn.runtime.service")
MAX_REQUEST_BYTES = 16 * 1024


class RuntimeHTTPServer:
    """Small dependency-free HTTP health/status endpoint for the runtime."""

    def __init__(self, host: str, port: int) -> None:
        self.host = host
        self.port = port
        self._server: asyncio.Server | None = None
        self._closing = False

    async def start(self) -> None:
        if self._server is not None:
            raise RuntimeError("HTTP server is already started")
        self._server = await asyncio.start_server(
            self._handle,
            self.host,
            self.port,
            limit=MAX_REQUEST_BYTES,
        )
        LOGGER.info("runtime HTTP listener started on %s:%s", self.host, self.port)

    async def close(self) -> None:
        if self._server is None:
            return
        self._closing = True
        self._server.close()
        await self._server.wait_closed()
        self._server = None

    async def _handle(
        self,
        reader: asyncio.StreamReader,
        writer: asyncio.StreamWriter,
    ) -> None:
        try:
            request_line = await asyncio.wait_for(reader.readline(), timeout=5)
            if len(request_line) > 4096:
                await self._respond(writer, 414, {"error": "request line too long"})
                return

            try:
                method, target, version = request_line.decode("ascii").strip().split(" ")
            except (UnicodeDecodeError, ValueError):
                await self._respond(writer, 400, {"error": "invalid request line"})
                return

            if version not in ("HTTP/1.0", "HTTP/1.1"):
                await self._respond(writer, 400, {"error": "unsupported HTTP version"})
                return

            content_length = 0
            while True:
                header = await asyncio.wait_for(reader.readline(), timeout=5)
                if header in (b"\r\n", b"\n", b""):
                    break
                if len(header) > 8192:
                    await self._respond(writer, 431, {"error": "header too large"})
                    return
                name, separator, value = header.partition(b":")
                if not separator:
                    await self._respond(writer, 400, {"error": "invalid header"})
                    return
                if name.strip().lower() == b"content-length":
                    try:
                        content_length = int(value.strip())
                    except ValueError:
                        await self._respond(writer, 400, {"error": "invalid content length"})
                        return

            if content_length < 0 or content_length > MAX_REQUEST_BYTES:
                await self._respond(writer, 413, {"error": "request body too large"})
                return
            if content_length:
                await asyncio.wait_for(reader.readexactly(content_length), timeout=5)

            path = target.split("?", 1)[0]
            if method != "GET":
                await self._respond(writer, 405, {"error": "method not allowed"})
            elif path == "/healthz":
                await self._respond(writer, 200, {"status": "ok"})
            elif path == "/readyz":
                await self._respond(
                    writer,
                    200,
                    {"status": "ready", "runtime_configured": False},
                )
            elif path == "/v1/runtime":
                await self._respond(
                    writer,
                    200,
                    {
                        "service": "kegryn-python-runtime",
                        "transport": "http-health",
                        "runtime_configured": False,
                        "media_bridge_configured": False,
                    },
                )
            else:
                await self._respond(writer, 404, {"error": "not found"})
        except (asyncio.TimeoutError, asyncio.IncompleteReadError):
            with suppress(Exception):
                await self._respond(writer, 408, {"error": "request timeout"})
        except Exception:
            LOGGER.exception("runtime HTTP request failed")
            with suppress(Exception):
                await self._respond(writer, 500, {"error": "internal server error"})
        finally:
            writer.close()
            with suppress(Exception):
                await writer.wait_closed()

    @staticmethod
    async def _respond(
        writer: asyncio.StreamWriter,
        status: int,
        payload: dict[str, object],
    ) -> None:
        reasons = {
            200: "OK",
            400: "Bad Request",
            404: "Not Found",
            405: "Method Not Allowed",
            408: "Request Timeout",
            413: "Content Too Large",
            414: "URI Too Long",
            431: "Request Header Fields Too Large",
            500: "Internal Server Error",
        }
        body = json.dumps(payload, separators=(",", ":")).encode("utf-8")
        headers = (
            f"HTTP/1.1 {status} {reasons[status]}\r\n"
            "Content-Type: application/json\r\n"
            f"Content-Length: {len(body)}\r\n"
            "Connection: close\r\n"
            "Cache-Control: no-store\r\n"
            "\r\n"
        ).encode("ascii")
        writer.write(headers + body)
        await writer.drain()


async def serve() -> None:
    """Run the HTTP host until SIGINT/SIGTERM and shut down cleanly."""
    host = os.getenv("RUNTIME_HTTP_HOST", "0.0.0.0")
    port = int(os.getenv("RUNTIME_HTTP_PORT", "8090"))
    server = RuntimeHTTPServer(host, port)
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()

    for sig in (signal.SIGINT, signal.SIGTERM):
        with suppress(NotImplementedError):
            loop.add_signal_handler(sig, stop.set)

    await server.start()
    LOGGER.info("runtime service process is accepting health requests")
    try:
        await stop.wait()
    finally:
        await server.close()


def main() -> None:
    logging.basicConfig(
        level=os.getenv("LOG_LEVEL", "INFO").upper(),
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )
    asyncio.run(serve())


if __name__ == "__main__":
    main()
