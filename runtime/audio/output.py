"""Audio output contracts and format conversion."""

from collections.abc import Awaitable, Callable
from typing import Protocol

from numpy.typing import NDArray

from ..frames.audio import AudioFrame
from .codecs import encode_pcm
from .formats import AudioFormat

FloatAudio = NDArray
AudioOutput = Callable[[AudioFrame], Awaitable[None]]


class InterruptibleAudioOutput(Protocol):
    """Audio sink that can discard buffered playback on barge-in."""

    async def flush(self, session_id: str) -> None:
        """Stop and discard queued audio for one session."""


def encode_audio(samples: FloatAudio, audio_format: AudioFormat) -> bytes:
    """Encode normalized float audio for a transport or provider adapter."""
    return encode_pcm(samples, audio_format)
