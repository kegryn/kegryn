from __future__ import annotations

from dataclasses import dataclass

from .base import Frame


@dataclass(frozen=True, slots=True)
class ControlFrame(Frame):
    """A command or signal that changes pipeline execution."""

    action: str
    reason: str | None = None


@dataclass(frozen=True, slots=True)
class SystemFrame(Frame):
    """An event describing runtime or session state."""

    event: str
    message: str | None = None
