"""Opt-in acceptance test for real control-plane authorization and tool execution."""

from __future__ import annotations

import asyncio
import os
from datetime import datetime, timezone
from typing import cast

import httpx
import pytest

from runtime.bridge.client import ControlPlaneClient
from runtime.bridge.protocol import ToolAuthorization
from runtime.processors.tools import ToolInvocationProcessor


def _required(name: str) -> str:
    value = os.environ.get(name, "").strip()
    if not value:
        pytest.skip(f"{name} is required for tool acceptance")
    return value


class AcceptanceHttpGateway:
    """Call a deployed acceptance gateway that consumes the ephemeral token."""

    def __init__(self, endpoint: str) -> None:
        self._endpoint = endpoint
        self._client = httpx.AsyncClient(timeout=15.0)

    async def execute(
        self,
        *,
        authorization: ToolAuthorization,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
        arguments: dict[str, object],
    ) -> dict[str, object]:
        response = await self._client.post(
            self._endpoint,
            json={
                "authorization": authorization.token,
                "call_id": call_id,
                "agent_id": agent_id,
                "task_id": task_id,
                "tool_name": tool_name,
                "operation": operation,
                "arguments": arguments,
            },
        )
        response.raise_for_status()
        result = response.json()
        if not isinstance(result, dict):
            raise AssertionError("acceptance gateway must return a JSON object")
        return cast(dict[str, object], result)

    async def close(self) -> None:
        await self._client.aclose()


def test_live_control_plane_authorizes_and_gateway_executes_tool() -> None:
    async def scenario() -> None:
        control_plane = ControlPlaneClient(
            _required("KEGRYN_ACCEPTANCE_CONTROL_PLANE_URL"),
            client_certificate=_required("KEGRYN_ACCEPTANCE_CLIENT_CERT"),
            client_key=_required("KEGRYN_ACCEPTANCE_CLIENT_KEY"),
            server_ca=_required("KEGRYN_ACCEPTANCE_SERVER_CA"),
        )
        gateway = AcceptanceHttpGateway(
            _required("KEGRYN_ACCEPTANCE_TOOL_GATEWAY_URL")
        )
        processor = ToolInvocationProcessor(control_plane, gateway)
        try:
            authorization = await control_plane.authorize_tool(
                call_id="acceptance-call",
                agent_id="acceptance-agent",
                task_id="acceptance-task",
                tool_name="acceptance_echo",
                operation="echo",
            )
            assert authorization.token
            assert authorization.expires_at > datetime.now(timezone.utc)

            result = await gateway.execute(
                authorization=authorization,
                call_id="acceptance-call",
                agent_id="acceptance-agent",
                task_id="acceptance-task",
                tool_name="acceptance_echo",
                operation="echo",
                arguments={"nonce": "kegryn-acceptance"},
            )
            assert result.get("nonce") == "kegryn-acceptance"
        finally:
            await processor.close()

    asyncio.run(scenario())
