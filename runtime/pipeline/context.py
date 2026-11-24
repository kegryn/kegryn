"""Per-session context shared by pipeline processors."""

from dataclasses import dataclass, field


@dataclass(slots=True)
class PipelineContext:
    """Mutable state scoped to one pipeline session."""

    session_id: str
    agent_id: str
    metadata: dict[str, object] = field(default_factory=dict)
