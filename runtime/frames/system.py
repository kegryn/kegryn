"""Runtime and session event frame definitions."""

from dataclasses import dataclass

from .base import Frame


@dataclass(frozen=True, slots=True)
class SystemFrame(Frame):
    """An event describing runtime or session state."""

    event: str
    message: str | None = None
