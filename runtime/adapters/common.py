"""Shared HTTP, SSE, and provider error handling for adapters."""

from __future__ import annotations

import json
from collections.abc import AsyncIterator
from dataclasses import dataclass
from typing import Any

import httpx


class ProviderError(RuntimeError):
    """A provider request or streaming session failed."""


@dataclass(frozen=True, slots=True)
class ProviderConfig:
    """Connection settings shared by HTTP-based provider adapters."""

    api_key: str
    base_url: str
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip():
            raise ValueError("provider API key must not be empty")
        if not self.base_url.startswith(("https://", "http://")):
            raise ValueError("provider base URL must use HTTP or HTTPS")
        if self.timeout <= 0:
            raise ValueError("provider timeout must be positive")


def create_http_client(config: ProviderConfig) -> httpx.AsyncClient:
    """Create a provider-scoped HTTP client with bounded timeouts."""
    return httpx.AsyncClient(
        base_url=config.base_url.rstrip("/"),
        headers={"Authorization": f"Bearer {config.api_key}"},
        timeout=httpx.Timeout(config.timeout, connect=min(config.timeout, 10.0)),
    )


async def raise_for_provider_error(response: httpx.Response) -> None:
    """Raise a sanitized error for non-success provider responses."""
    if response.is_success:
        return
    body = (await response.aread()).decode("utf-8", errors="replace")
    detail = body[:500].replace("\n", " ")
    raise ProviderError(
        f"provider request failed with HTTP {response.status_code}: {detail}"
    )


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


def require_text(value: object, field: str) -> str:
    """Validate a non-empty string returned by a provider."""
    if not isinstance(value, str) or not value.strip():
        raise ProviderError(f"provider response is missing {field}")
    return value.strip()
