"""Shared transport for adapter-owned provisioning checks."""

import json
import re
from typing import Any

import httpx

Selections = tuple[tuple[str, str], ...]


class BadRequest(Exception):
    def __init__(self, payload: dict[str, Any]) -> None:
        self.payload = payload


class CredentialRejected(Exception):
    """The provider explicitly rejected the key."""


class ModelUnavailable(Exception):
    """The provider cannot serve a requested model or role."""


def voice_selection(selection: str) -> tuple[str, str]:
    match = re.fullmatch(r"([A-Za-z0-9_-]+):([A-Za-z0-9_-]+)", selection)
    if not match or len(selection) > 255:
        raise ModelUnavailable
    return match[1], match[2]


async def get(url: str, headers: dict[str, str]) -> dict[str, Any]:
    payload = await fetch_json(url, headers)
    if not isinstance(payload, dict):
        raise ValueError("invalid provider response")
    return payload


async def fetch_json(url: str, headers: dict[str, str]) -> Any:
    # Never forward a key on redirect or propagate response content to the caller.
    async with httpx.AsyncClient(timeout=5, follow_redirects=False, trust_env=False) as client:
        async with client.stream("GET", url, headers=headers) as response:
            if response.status_code in (401, 403):
                raise CredentialRejected
            if response.status_code == 404:
                raise ModelUnavailable
            data = bytearray()
            async for chunk in response.aiter_bytes():
                if len(data) + len(chunk) > 2 * 1024 * 1024:
                    raise ValueError("oversized provider response")
                data.extend(chunk)
            if response.status_code == 400:
                raise BadRequest(json.loads(data))
            response.raise_for_status()

            return json.loads(data)
