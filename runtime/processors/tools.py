"""Fail-closed tool authorization and gateway execution stage."""

from collections.abc import Mapping
from typing import cast
from datetime import datetime, timezone
from typing import Protocol

from ..bridge.protocol import ToolAuthorization
from ..frames.base import Frame
from ..frames.tool import ToolCallFrame, ToolResultFrame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import AsyncCloseable


class ToolAuthorizer(Protocol):
    """Control-plane client contract used for per-invocation authorization."""

    async def authorize_tool(
        self,
        *,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
    ) -> ToolAuthorization:
        """Request a short-lived authorization for one operation."""


class ToolGateway(Protocol):
    """Remote execution boundary that validates and consumes the token."""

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
        """Execute one operation after validating its single-use token."""


class ToolInvocationProcessor(Processor):
    """Authorize every invocation independently before forwarding it."""

    def __init__(self, authorizer: ToolAuthorizer, gateway: ToolGateway) -> None:
        self._authorizer = authorizer
        self._gateway = gateway

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, ToolCallFrame):
            return (frame,)

        authorization = await self._authorizer.authorize_tool(
            call_id=context.session_id,
            agent_id=context.agent_id,
            task_id=frame.task_id,
            tool_name=frame.tool_name,
            operation=frame.operation,
        )
        now = datetime.now(timezone.utc)
        if not authorization.token or authorization.expires_at <= now:
            raise RuntimeError("control plane returned an invalid or expired authorization")

        result = await self._gateway.execute(
            authorization=authorization,
            call_id=context.session_id,
            agent_id=context.agent_id,
            task_id=frame.task_id,
            tool_name=frame.tool_name,
            operation=frame.operation,
            arguments=frame.arguments,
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

    async def close(self) -> None:
        """Close bridge and gateway clients when they own resources."""
        for client in (self._authorizer, self._gateway):
            if hasattr(client, "close"):
                await cast(AsyncCloseable, client).close()
