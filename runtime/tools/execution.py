"""Fail-closed tool authorization and gateway execution for agent sessions."""

from __future__ import annotations

import asyncio
from collections.abc import Mapping
from datetime import UTC, datetime
from time import monotonic
from typing import cast

from ..bridge.protocol import ToolAuthorization
from ..frames.tool import ToolCallFrame, ToolResultFrame
from ..telemetry.metrics import MetricRegistry
from .contracts import ToolAuthorizer, ToolDefinition, ToolGateway


class ToolExecutionError(RuntimeError):
    """Raised when an agent tool call is invalid or cannot be authorized."""


class ToolExecutor:
    """Authorize every agent tool invocation before calling the gateway."""

    def __init__(
        self,
        authorizer: ToolAuthorizer,
        gateway: ToolGateway,
        definitions: tuple[ToolDefinition, ...],
        metrics: MetricRegistry,
    ) -> None:
        self._authorizer = authorizer
        self._gateway = gateway
        self._definitions = {
            (item.name, item.operation): item for item in definitions
        }
        self._metrics = metrics
        self._closed = False

    async def execute(
        self,
        frame: ToolCallFrame,
        *,
        agent_id: str,
    ) -> ToolResultFrame:
        """Validate, authorize, and execute one declared tool operation."""
        if self._closed:
            raise ToolExecutionError("tool executor is closed")
        definition = self._definitions.get((frame.tool_name, frame.operation))
        if definition is None:
            raise ToolExecutionError("tool operation is not permitted for this agent")

        authorization_started = monotonic()
        try:
            authorization = await self._authorizer.authorize_tool(
                call_id=frame.session_id,
                agent_id=agent_id,
                task_id=frame.task_id,
                tool_name=frame.tool_name,
                operation=frame.operation,
            )
        finally:
            self._metrics.histogram(
                "runtime_tool_authorization_seconds"
            ).observe(monotonic() - authorization_started)

        if (
            not authorization.token
            or authorization.expires_at.tzinfo is None
            or authorization.expires_at <= datetime.now(UTC)
        ):
            raise ToolExecutionError(
                "control plane returned an invalid or expired authorization"
            )

        outcome = "success"
        execution_started = monotonic()
        try:
            result = await self._gateway.execute(
                authorization=authorization,
                call_id=frame.session_id,
                agent_id=agent_id,
                task_id=frame.task_id,
                tool_name=frame.tool_name,
                operation=frame.operation,
                arguments=frame.arguments,
            )
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            self._metrics.counter(
                "runtime_tool_executions_total", {"outcome": outcome}
            ).increment()
            self._metrics.histogram(
                "runtime_tool_execution_seconds"
            ).observe(monotonic() - execution_started)

        return ToolResultFrame(
            session_id=frame.session_id,
            sequence=frame.sequence,
            task_id=frame.task_id,
            tool_name=frame.tool_name,
            result=result,
            provider_call_id=frame.provider_call_id,
        )

    async def close(self) -> None:
        """Close bridge and gateway clients when they own resources."""
        if self._closed:
            return
        self._closed = True
        failures: list[BaseException] = []
        for client in (self._authorizer, self._gateway):
            close = getattr(client, "close", None)
            if close is not None:
                try:
                    await cast(object, close)()
                except BaseException as error:
                    failures.append(error)
        if failures:
            raise BaseExceptionGroup("tool executor cleanup failed", failures)
