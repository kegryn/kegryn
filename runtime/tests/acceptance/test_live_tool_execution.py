"""Opt-in acceptance test for real control-plane authorization and tool execution."""

from __future__ import annotations

import asyncio
import os
from collections.abc import Mapping
from typing import cast

import httpx
import pytest

from runtime.bridge.client import ControlPlaneClient
from runtime.bridge.protocol import ToolAuthorization
from runtime.frames.tool import ToolCallFrame, ToolResultFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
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
        arguments: Mapping[str, object],
    ) -> Mapping[str, object]:
        response = await self._client.post(
            self._endpoint,
            json={
                "authorization": authorization.token,
                "call_id": call_id,
                "agent_id": agent_id,
                "task_id": task_id,
                "tool_name": tool_name,
                "operation": operation,
                "arguments": dict(arguments),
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
        pipeline = Pipeline((processor,))
        try:
            frames = await pipeline.process(
                ToolCallFrame(
                    session_id="acceptance-call",
                    sequence=1,
                    task_id="acceptance-task",
                    tool_name="acceptance_echo",
                    operation="echo",
                    arguments={"nonce": "kegryn-acceptance"},
                ),
                PipelineContext(
                    session_id="acceptance-call",
                    agent_id="acceptance-agent",
                ),
            )
            assert len(frames) == 1
            assert isinstance(frames[0], ToolResultFrame)
            assert frames[0].result.get("nonce") == "kegryn-acceptance"
        finally:
            await pipeline.close()

    asyncio.run(scenario())
