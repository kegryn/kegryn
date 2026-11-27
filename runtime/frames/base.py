"""Shared frame types and metadata for the voice-agent runtime."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Frame:
    """Base class for immutable frames exchanged by runtime components."""

    session_id: str
    sequence: int
