"""Lifecycle state and transitions for agent instances."""

from enum import Enum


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
