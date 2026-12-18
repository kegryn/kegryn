"""Authenticated gRPC client for the Go control plane."""

from __future__ import annotations

import asyncio
import hashlib
import json
import logging
from collections.abc import Mapping
from datetime import UTC
from pathlib import Path
from uuid import uuid4

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from ..pipeline.contracts import ToolAuthorization
from ..telemetry.rpc import control_call

LOGGER = logging.getLogger(__name__)
PROTOCOL_VERSION = runtime_pb2.PROTOCOL_VERSION_V1


def canonical(arguments: Mapping[str, object]) -> bytes:
    return json.dumps(
        dict(arguments), sort_keys=True, separators=(",", ":"), allow_nan=False
    ).encode()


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
        self._target = target
        self._ca = Path(server_ca)
        self._cert = Path(client_certificate)
        self._key = Path(client_key)
        self._material = self._read_material()
        self._channel = self._connect(self._material)
        self._stub = runtime_pb2_grpc.ControlPlaneServiceStub(self._channel)
        self._timeout = timeout
        self._closed = False
        self.instance_id = str(uuid4())

    def _read_material(self) -> tuple[bytes, bytes, bytes]:
        cert = self._cert.read_bytes()
        key = cert if self._cert == self._key else self._key.read_bytes()
        return self._ca.read_bytes(), key, cert

    def _connect(self, material: tuple[bytes, bytes, bytes]) -> grpc.aio.Channel:
        return grpc.aio.secure_channel(
            self._target,
            grpc.ssl_channel_credentials(*material),
            options=(
                ("grpc.enable_http_proxy", 0),
                ("grpc.ssl_target_name_override", "server"),
                ("grpc.use_local_subchannel_pool", 1),
                ("grpc.enable_retries", 0),
                ("grpc.initial_reconnect_backoff_ms", 250),
                ("grpc.min_reconnect_backoff_ms", 500),
                ("grpc.max_reconnect_backoff_ms", 5000),
                ("grpc.max_receive_message_length", 1024 * 1024),
                ("grpc.max_send_message_length", 1024 * 1024),
            ),
        )

    async def _probe(self, stub: runtime_pb2_grpc.ControlPlaneServiceStub) -> None:
        response = await control_call(
            "CheckControlPlane",
            stub.CheckControlPlane,
            runtime_pb2.CheckControlPlaneRequest(protocol_version=PROTOCOL_VERSION),
            deadline_seconds=self._timeout,
        )
        if response.protocol_version != PROTOCOL_VERSION:
            raise BridgeError("incompatible control-plane protocol")

    async def check(self) -> None:
        """Probe the current channel or validate a replacement before swapping it."""
        try:
            material = await asyncio.to_thread(self._read_material)
        except OSError:
            LOGGER.warning("Cannot read renewed control-plane credentials")
            material = self._material
        if material != self._material:
            candidate = self._connect(material)
            stub = runtime_pb2_grpc.ControlPlaneServiceStub(candidate)
            try:
                await self._probe(stub)
            except (grpc.aio.AioRpcError, BridgeError):
                LOGGER.warning("Replacement control-plane channel failed verification")
            else:
                old = self._channel
                self._channel, self._stub, self._material = candidate, stub, material
                # New calls use the replacement. Existing calls retain their original deadline.
                await old.close(grace=self._timeout)
                return
            finally:
                if candidate is not self._channel:
                    await candidate.close()
        await self._probe(self._stub)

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
