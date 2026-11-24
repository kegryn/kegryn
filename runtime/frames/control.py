"""Pipeline control frame definitions."""

from dataclasses import dataclass

from .base import Frame


@dataclass(frozen=True, slots=True)
class ControlFrame(Frame):
    """A command or signal that changes pipeline execution."""

    action: str
    reason: str | None = None
