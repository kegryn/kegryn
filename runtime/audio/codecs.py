"""Low-level PCM decoding and encoding helpers."""

from __future__ import annotations

import numpy as np
from numpy.typing import NDArray

from .formats import AudioFormat, SampleFormat

FloatAudio = NDArray[np.float32]


def decode_pcm(data: bytes | bytearray | memoryview, audio_format: AudioFormat) -> FloatAudio:
    """Decode interleaved PCM bytes into normalized float32 samples.

    The returned array has shape (frames, channels). Input must contain complete
    sample frames; malformed or empty payloads are rejected.
    """
    if not data:
        raise ValueError("audio payload must not be empty")
    if len(data) % audio_format.bytes_per_frame:
        raise ValueError("audio payload ends with an incomplete sample frame")

    if audio_format.sample_format is SampleFormat.PCM_S16LE:
        samples = np.frombuffer(data, dtype="<i2").astype(np.float32)
        samples *= 1.0 / 32768.0
    elif audio_format.sample_format is SampleFormat.PCM_F32LE:
        samples = np.frombuffer(data, dtype="<f4").astype(np.float32, copy=True)
        if not np.isfinite(samples).all():
            raise ValueError("PCM float payload contains non-finite samples")
        if np.any(np.abs(samples) > 1.0):
            raise ValueError("normalized PCM float samples must be in [-1, 1]")
    else:
        raise ValueError(f"unsupported sample format: {audio_format.sample_format}")

    return samples.reshape(-1, audio_format.channels)


def encode_pcm(samples: FloatAudio, audio_format: AudioFormat) -> bytes:
    """Encode normalized float32 samples into the requested PCM format."""
    audio = np.asarray(samples, dtype=np.float32)
    if audio.ndim == 1:
        audio = audio.reshape(-1, 1)
    if audio.ndim != 2 or audio.shape[1] != audio_format.channels:
        raise ValueError("audio shape does not match the configured channel count")
    if audio.size == 0:
        return b""
    if not np.isfinite(audio).all():
        raise ValueError("audio contains non-finite samples")

    clipped = np.clip(audio, -1.0, 1.0)
    if audio_format.sample_format is SampleFormat.PCM_S16LE:
        encoded = np.rint(clipped * 32767.0).astype("<i2")
    elif audio_format.sample_format is SampleFormat.PCM_F32LE:
        encoded = clipped.astype("<f4", copy=False)
    else:
        raise ValueError(f"unsupported sample format: {audio_format.sample_format}")
    return encoded.tobytes()
