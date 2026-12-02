"""Contracts for session-scoped real-time agent execution."""

from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass
from typing import Protocol

from ..frames.base import Frame
from ..privacy.service import TranscriptPrivacy
from ..telemetry.metrics import MetricRegistry
from ..telemetry.tracing import Tracer
from ..tools.execution import ToolExecutor
from .config import AgentConfig


@dataclass(frozen=True, slots=True)
class AgentSessionContext:
    """Dependencies and identity bound to one agent conversation."""

    session_id: str
    config: AgentConfig
    metrics: MetricRegistry
    tracer: Tracer
    metadata: dict[str, object]
    privacy: TranscriptPrivacy | None = None
    tools: ToolExecutor | None = None

    @property
    def agent_id(self) -> str:
        """Return the configured agent identifier."""
        return self.config.agent_id


class AgentConversation(Protocol):
    """One live, stateful real-time conversation owned by a runtime session."""

    async def handle(self, frame: Frame) -> tuple[Frame, ...]:
        """Consume one ordered runtime event and emit runtime events."""

    async def close(self) -> None:
        """Cancel provider activity and release conversation-scoped resources."""


class AgentExecution(Protocol):
    """Factory for isolated real-time conversations belonging to one agent."""

    async def open_session(self, context: AgentSessionContext) -> AgentConversation:
        """Create and initialize a conversation for a new live session."""

    async def close(self) -> None:
        """Release agent-scoped provider resources after its sessions have closed."""
