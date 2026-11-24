"""Audio output format conversion."""

from numpy.typing import NDArray

from .codecs import encode_pcm
from .formats import AudioFormat

FloatAudio = NDArray


def encode_audio(samples: FloatAudio, audio_format: AudioFormat) -> bytes:
    """Encode normalized float audio for a transport or provider adapter."""
    return encode_pcm(samples, audio_format)
