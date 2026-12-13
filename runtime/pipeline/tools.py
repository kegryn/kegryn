"""Fail-closed tool authorization and gateway execution stage."""

from __future__ import annotations

import asyncio
from collections.abc import Mapping
from datetime import UTC, datetime
from time import monotonic
from typing import Protocol

from .contracts import (
    ActionDenied,
    Frame,
    PipelineContext,
    Processor,
    ToolAuthorization,
    ToolCallFrame,
    ToolResultFrame,
)


class ToolAuthorizer(Protocol):
    """Control-plane client contract used for per-invocation authorization."""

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
        """Request a short-lived authorization for one operation."""


class ToolGateway(Protocol):
    """Remote execution boundary that validates and consumes the token."""

    async def execute(
        self,
        *,
        authorization: ToolAuthorization,
        session_id: str,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
        arguments: Mapping[str, object],
    ) -> Mapping[str, object]:
        """Execute one operation after validating its single-use token."""


class ToolInvocationProcessor(Processor):
    """Authorize each invocation through clients owned by the worker."""

    def __init__(self, authorizer: ToolAuthorizer, gateway: ToolGateway) -> None:
        self._authorizer = authorizer
        self._gateway = gateway

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, ToolCallFrame):
            return (frame,)

        started_at = monotonic()
        try:
            authorization = await self._authorizer.authorize_tool(
                organization_id=str(context.metadata.get("organization_id", "")),
                session_id=context.session_id,
                session_generation=int(str(context.metadata.get("session_generation", 0))),
                arguments=frame.arguments,
                call_id=str(context.metadata.get("call_id", context.session_id)),
                agent_id=context.agent_id,
                task_id=frame.task_id,
                tool_name=frame.tool_name,
                operation=frame.operation,
            )
        except ActionDenied:
            return (
                ToolResultFrame(
                    session_id=frame.session_id,
                    sequence=frame.sequence,
                    task_id=frame.task_id,
                    tool_name=frame.tool_name,
                    result={"state": "denied"},
                    provider_call_id=frame.provider_call_id,
                ),
            )
        finally:
            if context.metrics is not None:
                context.metrics.histogram("runtime_tool_authorization_seconds").observe(
                    monotonic() - started_at
                )
        now = datetime.now(UTC)
        if not authorization.token or authorization.expires_at <= now:
            raise RuntimeError("control plane returned an invalid or expired authorization")

        started_at = monotonic()
        outcome = "success"
        try:
            result = await self._gateway.execute(
                authorization=authorization,
                session_id=context.session_id,
                call_id=str(context.metadata.get("call_id", context.session_id)),
                agent_id=context.agent_id,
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
            if context.metrics is not None:
                context.metrics.counter(
                    "runtime_tool_executions_total", {"outcome": outcome}
                ).increment()
                context.metrics.histogram("runtime_tool_execution_seconds").observe(
                    monotonic() - started_at
                )
        return (
            ToolResultFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                task_id=frame.task_id,
                tool_name=frame.tool_name,
                result=result,
                provider_call_id=frame.provider_call_id,
            ),
        )
