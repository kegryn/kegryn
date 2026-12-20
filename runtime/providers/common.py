"""Shared HTTP, SSE, WebSocket, and provider error handling for adapters."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager, suppress
from dataclasses import dataclass, field
from typing import TYPE_CHECKING, Any

import httpx
from websockets.asyncio.client import connect
from websockets.exceptions import ConnectionClosed, InvalidStatus

if TYPE_CHECKING:
    from websockets.asyncio.client import ClientConnection


class ProviderSocket(connect):
    """Keep credentials, audio and transcripts on the configured endpoint."""

    def process_redirect(self, exc: Exception) -> Exception:
        return exc


class ProviderError(RuntimeError):
    """A provider request or streaming session failed."""


class ProviderDisconnected(ProviderError):
    """A transport failure interrupted a live stream."""


class RateLimited(ProviderDisconnected):
    """Do not retry this endpoint immediately."""


class ProviderRejected(ProviderError):
    """Invalid credentials, permissions or request parameters."""


def status_error(status: int) -> ProviderError:
    if status == 429:
        return RateLimited("provider rate limited")
    if status in (408, 500, 502, 503, 504):
        return ProviderDisconnected(f"provider unavailable (HTTP {status})")
    return ProviderRejected(f"provider rejected request (HTTP {status})")


def websocket_error(error: Exception) -> ProviderError:
    if isinstance(error, InvalidStatus):
        return status_error(error.response.status_code)
    if isinstance(error, ConnectionClosed):
        code = error.rcvd.code if error.rcvd else 1006
        if code == 1013:
            return RateLimited("provider busy")
        if code not in (1000, 1001, 1006, 1011, 1012):
            return ProviderRejected("provider rejected stream")
    elif not isinstance(error, OSError):
        return ProviderError("invalid provider stream")
    return ProviderDisconnected("provider disconnected")


@dataclass(frozen=True, slots=True)
class ProviderConfig:
    """Connection settings shared by HTTP-based provider adapters."""

    api_key: str = field(repr=False)
    base_url: str
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip():
            raise ValueError("provider API key must not be empty")
        if not self.base_url.startswith("https://"):
            raise ValueError("provider base URL must use HTTPS")
        if self.timeout <= 0:
            raise ValueError("provider timeout must be positive")


def create_http_client(config: ProviderConfig) -> httpx.AsyncClient:
    """Create a provider-scoped HTTP client with bounded timeouts."""
    return httpx.AsyncClient(
        base_url=config.base_url.rstrip("/"),
        headers={"Authorization": f"Bearer {config.api_key}"},
        limits=httpx.Limits(max_connections=2, max_keepalive_connections=1, keepalive_expiry=45),
        timeout=httpx.Timeout(config.timeout, connect=min(config.timeout, 10.0)),
    )


def raise_for_provider_error(response: httpx.Response) -> None:
    """Raise an error without exposing provider response bodies or credentials."""
    if not response.is_success:
        raise status_error(response.status_code)


async def iter_sse(response: httpx.Response) -> AsyncIterator[dict[str, Any]]:
    """Yield decoded JSON payloads from a Server-Sent Events response."""
    data_lines: list[str] = []
    async for raw_line in response.aiter_lines():
        line = raw_line.strip()
        if not line:
            if data_lines:
                payload = "\n".join(data_lines)
                data_lines.clear()
                if payload != "[DONE]":
                    try:
                        decoded = json.loads(payload)
                    except json.JSONDecodeError as error:
                        raise ProviderError("provider returned malformed SSE JSON") from error
                    if isinstance(decoded, dict):
                        yield decoded
            continue
        if line.startswith("data:"):
            data_lines.append(line[5:].lstrip())

    if data_lines:
        payload = "\n".join(data_lines)
        if payload != "[DONE]":
            try:
                decoded = json.loads(payload)
            except json.JSONDecodeError as error:
                raise ProviderError("provider returned malformed SSE JSON") from error
            if isinstance(decoded, dict):
                yield decoded


@asynccontextmanager
async def stream_websocket_audio(
    websocket: ClientConnection,
    audio: AsyncIterator[bytes],
    end_message: str,
    *,
    provider: str,
) -> AsyncIterator[None]:
    """Send audio while the caller receives events, then join the sender."""

    async def send_audio() -> None:
        try:
            async for chunk in audio:
                if chunk:
                    await websocket.send(chunk)
            await websocket.send(end_message)
        except BaseException:
            # Closing wakes the receiver when the audio source or sender fails.
            with suppress(Exception):
                await websocket.close()
            raise

    sender = asyncio.create_task(send_audio())
    try:
        yield
    finally:
        if not sender.done():
            sender.cancel()
        (result,) = await asyncio.gather(sender, return_exceptions=True)
        if isinstance(result, Exception):
            if isinstance(result, (ConnectionClosed, OSError)):
                raise websocket_error(result) from None
            raise ProviderError(f"{provider} audio source or sender failed") from None
