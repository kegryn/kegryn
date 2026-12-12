"""Authenticated gRPC client for the Go control plane."""

from __future__ import annotations

from datetime import UTC
from pathlib import Path

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from .protocol import ToolAuthorization


class BridgeError(RuntimeError):
    """Raised when the control plane cannot authorize a tool invocation."""


class ControlPlaneClient:
    """Requests per-invocation authorization from the Go control plane over mTLS gRPC."""

    def __init__(
        self,
        target: str,
        *,
        client_certificate: str,
        client_key: str,
        server_ca: str,
        timeout: float = 2.0,
    ) -> None:
        credentials = grpc.ssl_channel_credentials(
            root_certificates=Path(server_ca).read_bytes(),
            private_key=Path(client_key).read_bytes(),
            certificate_chain=Path(client_certificate).read_bytes(),
        )
        self._channel = grpc.aio.secure_channel(
            target,
            credentials,
            options=(
                ("grpc.enable_http_proxy", 0),
                ("grpc.keepalive_time_ms", 30_000),
                ("grpc.keepalive_timeout_ms", 10_000),
                ("grpc.keepalive_permit_without_calls", 1),
                ("grpc.max_receive_message_length", 1024 * 1024),
                ("grpc.max_send_message_length", 1024 * 1024),
            ),
        )
        self._stub = runtime_pb2_grpc.ControlPlaneServiceStub(self._channel)
        self._timeout = timeout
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
        request = runtime_pb2.AuthorizeToolRequest(
            call_id=call_id,
            agent_id=agent_id,
            task_id=task_id,
            tool_name=tool_name,
            operation=operation,
        )
        try:
            response = await self._stub.AuthorizeTool(request, timeout=self._timeout)
            expires_at = response.expires_at.ToDatetime(tzinfo=UTC)
            if not response.token:
                raise ValueError("empty authorization token")
            return ToolAuthorization(token=response.token, expires_at=expires_at)
        except (grpc.aio.AioRpcError, ValueError) as exc:
            raise BridgeError("tool invocation authorization failed") from exc

    async def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        await self._channel.close(grace=5)

    async def __aenter__(self) -> ControlPlaneClient:
        if self._closed:
            raise BridgeError("control-plane client is closed")
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.close()
