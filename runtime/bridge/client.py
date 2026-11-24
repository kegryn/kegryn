"""Authenticated client for the Go control-plane bridge."""

import ssl
from datetime import datetime
from typing import cast

import httpx

from runtime.bridge.protocol import (
    AuthorizationPayload,
    InvocationPayload,
    ToolAuthorization,
)


class BridgeError(RuntimeError):
    """Raised when the control plane cannot authorize a tool invocation."""


class ControlPlaneClient:
    """Requests per-invocation authorization from the Go control plane."""

    def __init__(
        self,
        base_url: str,
        *,
        client_certificate: str,
        client_key: str,
        server_ca: str,
        timeout: float = 2.0,
    ) -> None:
        context = ssl.create_default_context(cafile=server_ca)
        context.load_cert_chain(client_certificate, client_key)
        self._client = httpx.AsyncClient(
            base_url=base_url.rstrip("/"),
            verify=context,
            timeout=timeout,
            limits=httpx.Limits(max_connections=100, max_keepalive_connections=20),
        )
        self._closed = False

    async def authorize_tool(
        self,
        *,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
    ) -> ToolAuthorization:
        if self._closed:
            raise BridgeError("control-plane client is closed")
        payload: InvocationPayload = {
            "call_id": call_id,
            "agent_id": agent_id,
            "task_id": task_id,
            "tool_name": tool_name,
            "operation": operation,
        }
        try:
            response = await self._client.post(
                "/internal/runtime/v1/tool-authorizations",
                json=payload,
            )
            response.raise_for_status()
            body = cast(AuthorizationPayload, response.json())
            expires_at = datetime.fromisoformat(
                body["expires_at"].replace("Z", "+00:00")
            )
            if expires_at.tzinfo is None or not body["token"]:
                raise ValueError("invalid authorization response")
            return ToolAuthorization(token=body["token"], expires_at=expires_at)
        except (httpx.HTTPError, KeyError, TypeError, ValueError) as exc:
            raise BridgeError("tool invocation authorization failed") from exc

    async def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        await self._client.aclose()

    async def __aenter__(self) -> "ControlPlaneClient":
        if self._closed:
            raise BridgeError("control-plane client is closed")
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.close()
