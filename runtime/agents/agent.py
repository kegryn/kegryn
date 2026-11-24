"""Agent runtime instance."""

from dataclasses import dataclass, field

from runtime.agents.config import AgentConfig
from runtime.agents.lifecycle import AgentLifecycle, AgentState


@dataclass(slots=True)
class Agent:
    """A configured agent instance with an explicit lifecycle.

    An agent describes the reusable runtime identity/configuration. Individual
    calls remain isolated in session objects and execute on runtime workers.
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
