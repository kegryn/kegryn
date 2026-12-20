from __future__ import annotations

from dataclasses import dataclass

from .base import Frame


@dataclass(frozen=True, slots=True)
class TextFrame(Frame):
    """Recognized or generated text associated with a runtime session."""

    text: str
    is_final: bool = False
    role: str = "user"
