"""Configuration for a voice-agent runtime instance."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class AgentConfig:
    """Immutable identity and prompt configuration for an agent.

    Provider credentials and tool authorization are deliberately excluded.
    Those belong to provider-specific secret handling and the Control Plane's
    per-invocation authorization flow, not to an agent definition.
    """

    agent_id: str
    name: str
    instructions: str = ""

    def __post_init__(self) -> None:
        if not self.agent_id.strip():
            raise ValueError("agent_id must not be empty")
        if not self.name.strip():
            raise ValueError("name must not be empty")
