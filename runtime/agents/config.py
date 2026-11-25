"""Configuration for a voice-agent runtime instance."""

from dataclasses import dataclass

from runtime.processors.contracts import ToolDefinition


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
