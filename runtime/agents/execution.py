"""Contracts for real-time agent execution.

The runtime creates one conversation instance per live session. Provider-specific
streaming and tool orchestration live behind this boundary; the runtime does not
compose independent STT, language-model, and TTS processors.
"""

from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass
from typing import Protocol

from ..frames.base import Frame
from ..telemetry.metrics import MetricRegistry
from ..telemetry.tracing import Tracer
from .config import AgentConfig


@dataclass(frozen=True, slots=True)
class AgentSessionContext:
    """Immutable runtime dependencies and identity for one agent conversation."""

    session_id: str
    config: AgentConfig
    metrics: MetricRegistry
    tracer: Tracer
    metadata: Mapping[str, object]

    @property
    def agent_id(self) -> str:
        """Return the configured agent identifier."""
        return self.config.agent_id


class AgentConversation(Protocol):
    """One live, stateful real-time conversation owned by a runtime session."""

    async def handle(self, frame: Frame) -> tuple[Frame, ...]:
        """Consume a runtime event and emit zero or more runtime events."""

    async def close(self) -> None:
        """Cancel provider activity and release conversation-scoped resources."""


class AgentExecution(Protocol):
    """Factory for isolated real-time conversations belonging to one agent."""

    async def open_session(self, context: AgentSessionContext) -> AgentConversation:
        """Create and initialize a conversation for a new live session."""

    async def close(self) -> None:
        """Release agent-scoped provider resources after its sessions have closed."""
