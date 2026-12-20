from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Frame:
    """Base class for immutable frames exchanged by runtime components."""

    session_id: str
    sequence: int
