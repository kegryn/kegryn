"""Canonical audio formats used at runtime boundaries."""

from __future__ import annotations

import struct
from dataclasses import dataclass
from enum import StrEnum

import numpy as np
from numpy.typing import NDArray


class SampleFormat(StrEnum):
    """Supported PCM sample encodings."""

    PCM_S16LE = "pcm_s16le"
    PCM_F32LE = "pcm_f32le"


@dataclass(frozen=True, slots=True)
class AudioFormat:
    """Interleaved PCM audio format."""

    sample_rate: int
    channels: int = 1
    sample_format: SampleFormat = SampleFormat.PCM_S16LE

    def __post_init__(self) -> None:
        if self.sample_rate <= 0:
            raise ValueError("sample_rate must be positive")
        if self.channels not in (1, 2):
            raise ValueError("only mono and stereo PCM are supported")

    @property
    def bytes_per_sample(self) -> int:
        return 2 if self.sample_format is SampleFormat.PCM_S16LE else 4

    @property
    def bytes_per_frame(self) -> int:
        return self.bytes_per_sample * self.channels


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


def decode_g711(payload: bytes, payload_type: int) -> bytes:
    samples = []
    for value in payload:
        if payload_type == 0:
            u = (~value) & 255
            magnitude = (((u & 15) << 3) + 132) << ((u >> 4) & 7)
            sample = 132 - magnitude if u & 128 else magnitude - 132
        elif payload_type == 8:
            a = value ^ 85
            segment = (a >> 4) & 7
            magnitude = (a & 15) << 4
            magnitude += 8 if segment == 0 else 264
            if segment > 1:
                magnitude <<= segment - 1
            sample = magnitude if a & 128 else -magnitude
        else:
            raise ValueError("unsupported RTP codec")
        samples.append(sample)
    return struct.pack("<" + "h" * len(samples), *samples)


def encode_pcmu(pcm: bytes) -> bytes:
    result = bytearray()
    for (sample,) in struct.iter_unpack("<h", pcm):
        sign = 128 if sample < 0 else 0
        magnitude = min(abs(sample), 32635) + 132
        exponent = max(0, magnitude.bit_length() - 8)
        mantissa = (magnitude >> (exponent + 3)) & 15
        result.append((~(sign | (exponent << 4) | mantissa)) & 255)
    return bytes(result)
