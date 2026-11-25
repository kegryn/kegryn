"""Tool invocation and result frames exchanged within a session."""

from dataclasses import dataclass
from typing import Mapping

from .base import Frame


@dataclass(frozen=True, slots=True)
class ToolCallFrame(Frame):
    """A model- or agent-requested tool operation awaiting authorization."""

    task_id: str
    tool_name: str
    operation: str
    arguments: Mapping[str, object]

    def __post_init__(self) -> None:
        if not self.task_id.strip():
            raise ValueError("task_id must not be empty")
        if not self.tool_name.strip():
            raise ValueError("tool_name must not be empty")
        if not self.operation.strip():
            raise ValueError("operation must not be empty")


@dataclass(frozen=True, slots=True)
class ToolResultFrame(Frame):
    """Result returned by the authorized tool gateway."""

    task_id: str
    tool_name: str
    result: Mapping[str, object]
