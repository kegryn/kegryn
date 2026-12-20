from __future__ import annotations

from dataclasses import dataclass

from .base import Frame


@dataclass(frozen=True, slots=True)
class AudioFrame(Frame):
    """A chunk of audio associated with a runtime session."""

    data: bytes
    sample_rate: int
    channels: int
    # Exclusive text offsets and PCM sample ends relative to this TTS request.
    word_ends: tuple[tuple[int, int], ...] = ()
