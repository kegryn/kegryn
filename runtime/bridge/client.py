"""Authenticated gRPC client for the Go control plane."""

from __future__ import annotations

import hashlib
import json
from collections.abc import Mapping
from datetime import UTC
from uuid import uuid4

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from ..providers.contracts import ToolAuthorization
from ..telemetry.rpc import control_call
from .interceptors import ControlAuthentication

PROTOCOL_VERSION = runtime_pb2.PROTOCOL_VERSION_V1


def canonical(arguments: Mapping[str, object]) -> bytes:
    return json.dumps(
        dict(arguments), sort_keys=True, separators=(",", ":"), allow_nan=False
    ).encode()


class BridgeError(RuntimeError):
    """Raised when the control plane cannot authorize a tool invocation."""


class ControlPlaneClient:
    """Requests per-invocation authorization from the Go control plane over private gRPC."""

    def __init__(
        self,
        target: str,
        *,
        token: str,
        timeout: float = 2.0,
    ) -> None:
        self._channel = grpc.aio.insecure_channel(
            target,
            interceptors=[ControlAuthentication(token)],
            options=(
                ("grpc.enable_http_proxy", 0),
                ("grpc.enable_retries", 0),
                ("grpc.initial_reconnect_backoff_ms", 250),
                ("grpc.min_reconnect_backoff_ms", 500),
                ("grpc.max_reconnect_backoff_ms", 5000),
                ("grpc.max_receive_message_length", 1024 * 1024),
                ("grpc.max_send_message_length", 1024 * 1024),
            ),
        )
        self._stub = runtime_pb2_grpc.ControlPlaneServiceStub(self._channel)
        self._timeout = timeout
        self._closed = False
        self.instance_id = str(uuid4())

    async def check(self) -> None:
        response = await control_call(
            "CheckControlPlane",
            self._stub.CheckControlPlane,
            runtime_pb2.CheckControlPlaneRequest(protocol_version=PROTOCOL_VERSION),
            deadline_seconds=self._timeout,
        )
        if response.protocol_version != PROTOCOL_VERSION:
            raise BridgeError("incompatible control-plane protocol")

    async def authorize_tool(
        self,
        *,
        organization_id: str,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
        session_id: str,
        session_generation: int,
        arguments: Mapping[str, object],
    ) -> ToolAuthorization:
        if self._closed:
            raise BridgeError("control-plane client is closed")
        request = runtime_pb2.AuthorizeToolRequest(
            organization_id=organization_id,
            instance_id=self.instance_id,
            call_id=call_id,
            agent_id=agent_id,
            task_id=task_id,
            tool_name=tool_name,
            operation=operation,
            session_id=session_id,
            session_generation=session_generation,
            arguments_digest=hashlib.sha256(canonical(arguments)).digest(),
        )
        try:
            response = await control_call(
                "AuthorizeTool", self._stub.AuthorizeTool, request, deadline_seconds=self._timeout
            )
            expires_at = response.expires_at.ToDatetime(tzinfo=UTC)
            if not response.token:
                raise ValueError("empty authorization token")
            return ToolAuthorization(token=response.token, expires_at=expires_at)
        except (grpc.aio.AioRpcError, ValueError) as exc:
            raise BridgeError("tool invocation authorization failed") from exc

    async def execute(
        self,
        *,
        authorization: ToolAuthorization,
        session_id: str,
        task_id: str,
        arguments: Mapping[str, object],
        **_: object,
    ) -> Mapping[str, object]:
        response = await control_call(
            "ExecuteTool",
            self._stub.ExecuteTool,
            runtime_pb2.ExecuteToolRequest(
                token=authorization.token,
                session_id=session_id,
                task_id=task_id,
                arguments=canonical(arguments),
                instance_id=self.instance_id,
            ),
            deadline_seconds=self._timeout,
        )
        result = json.loads(response.result)
        if not isinstance(result, dict):
            raise BridgeError("invalid gateway response")
        return result

    async def search_knowledge(
        self, *, session_id: str, generation: int, query: str
    ) -> Mapping[str, object]:
        try:
            response = await control_call(
                "SearchKnowledge",
                self._stub.SearchKnowledge,
                runtime_pb2.SearchKnowledgeRequest(
                    session_id=session_id,
                    instance_id=self.instance_id,
                    generation=generation,
                    query=query,
                ),
                deadline_seconds=4.0,
            )
        except grpc.aio.AioRpcError:
            return {"status": "unavailable", "excerpts": []}
        return {
            "excerpts": [
                {"source_id": excerpt.source_id, "text": excerpt.text}
                for excerpt in response.excerpts
            ]
        }

    async def renew(self, session: str, instance: str, generation: int) -> None:
        await control_call(
            "RenewSession",
            self._stub.RenewSession,
            runtime_pb2.RenewSessionRequest(
                session_id=session, instance_id=instance, generation=generation
            ),
            deadline_seconds=self._timeout,
        )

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


class BridgeLifecycle:
    """Owns the bridge client's startup and shutdown lifecycle."""

    def __init__(self, client: ControlPlaneClient) -> None:
        self._client = client
        self._started = False

    @property
    def started(self) -> bool:
        return self._started

    async def start(self) -> None:
        if self._started:
            raise RuntimeError("control-plane bridge is already started")
        self._started = True

    async def stop(self) -> None:
        if not self._started:
            return
        await self._client.close()
        self._started = False
