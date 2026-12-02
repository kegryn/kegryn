"""Agent-approved tool declarations and invocation contracts."""

from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass
from typing import Protocol

from ..bridge.protocol import ToolAuthorization


@dataclass(frozen=True, slots=True)
class ToolDefinition:
    """A tool explicitly permitted by an agent configuration."""

    name: str
    description: str
    operation: str
    parameters: Mapping[str, object]

    def __post_init__(self) -> None:
        if not self.name.strip() or not self.operation.strip():
            raise ValueError("tool name and operation must not be empty")


class ToolAuthorizer(Protocol):
    """Control-plane client contract for per-invocation authorization."""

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
