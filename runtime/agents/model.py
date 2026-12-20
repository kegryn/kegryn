from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum

from ..providers.contracts import ToolDefinition


@dataclass(frozen=True, slots=True)
class AgentConfig:
    """Immutable agent identity, instructions, and permitted tool declarations.

    Provider credentials and tool authorization are deliberately excluded.
    """

    agent_id: str
    name: str
    instructions: str = ""
    tools: tuple[ToolDefinition, ...] = ()

    def __post_init__(self) -> None:
        if not self.agent_id.strip():
            raise ValueError("agent_id must not be empty")
        if not self.name.strip():
            raise ValueError("name must not be empty")
        names = [tool.name for tool in self.tools]
        if len(names) != len(set(names)):
            raise ValueError("agent tool names must be unique")


class AgentState(Enum):
    """States supported by an agent instance."""

    CREATED = "created"
    RUNNING = "running"
    STOPPED = "stopped"
    FAILED = "failed"


class AgentLifecycle:
    """Enforces valid agent lifecycle transitions."""

    def __init__(self) -> None:
        self._state = AgentState.CREATED
        self._failure: str | None = None

    @property
    def state(self) -> AgentState:
        """Return the current lifecycle state."""
        return self._state

    @property
    def failure(self) -> str | None:
        """Return the recorded failure message, if any."""
        return self._failure

    def start(self) -> None:
        """Move a newly created agent into the running state."""
        if self._state is not AgentState.CREATED:
            raise RuntimeError(f"cannot start an agent in state {self._state.value}")
        self._state = AgentState.RUNNING

    def stop(self) -> None:
        """Stop a running, failed, or not-yet-started agent."""
        if self._state not in (AgentState.CREATED, AgentState.RUNNING, AgentState.FAILED):
            raise RuntimeError(f"cannot stop an agent in state {self._state.value}")
        self._state = AgentState.STOPPED

    def fail(self, error: str) -> None:
        """Mark an agent as failed and retain a safe diagnostic message."""
        if self._state in (AgentState.STOPPED, AgentState.FAILED):
            raise RuntimeError(f"cannot fail an agent in state {self._state.value}")
        if not error.strip():
            raise ValueError("failure message must not be empty")
        self._failure = error
        self._state = AgentState.FAILED


@dataclass(slots=True)
class Agent:
    """A configured agent instance with an explicit lifecycle.

    An agent describes the reusable runtime identity/configuration. Individual
    calls remain isolated in session objects.
    """

    config: AgentConfig
    _lifecycle: AgentLifecycle = field(default_factory=AgentLifecycle, init=False, repr=False)

    @property
    def agent_id(self) -> str:
        """Return the configured agent identifier."""
        return self.config.agent_id

    @property
    def state(self) -> AgentState:
        """Return the current lifecycle state."""
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        """Return the failure message when the agent has failed."""
        return self._lifecycle.failure

    def start(self) -> None:
        """Mark the agent ready to accept runtime sessions."""
        self._lifecycle.start()

    def stop(self) -> None:
        """Stop the agent from accepting new runtime sessions."""
        self._lifecycle.stop()

    def fail(self, error: str) -> None:
        """Record an unrecoverable agent runtime failure."""
        self._lifecycle.fail(error)
