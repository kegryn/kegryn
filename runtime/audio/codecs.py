"""Canonical audio formats used at runtime boundaries."""

from __future__ import annotations

from dataclasses import dataclass
from enum import StrEnum

import numpy as np
from numpy.typing import NDArray

TELEPHONY_RATE = 8000
PACKET_MS = 20
PACKET_SAMPLES = TELEPHONY_RATE * PACKET_MS // 1000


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


def decode_pcm(
    data: bytes | bytearray | memoryview,
    audio_format: AudioFormat,
    *,
    scratch: FloatAudio | None = None,
) -> FloatAudio:
    """Decode interleaved PCM bytes into normalized float32 samples.

    The returned array has shape (frames, channels). Input must contain complete
    sample frames; malformed or empty payloads are rejected.
    """
    if not data:
        raise ValueError("audio payload must not be empty")
    if len(data) % audio_format.bytes_per_frame:
        raise ValueError("audio payload ends with an incomplete sample frame")

    if audio_format.sample_format is SampleFormat.PCM_S16LE:
        raw = np.frombuffer(data, dtype="<i2")
        out = scratch[: raw.size] if scratch is not None and raw.size <= scratch.size else None
        samples: FloatAudio = np.multiply(raw, 1.0 / 32768.0, dtype=np.float32, out=out)
    elif audio_format.sample_format is SampleFormat.PCM_F32LE:
        samples = np.frombuffer(data, dtype="<f4").astype(np.float32, copy=True)
        if not np.isfinite(samples).all():
            raise ValueError("PCM float payload contains non-finite samples")
        if np.any(np.abs(samples) > 1.0):
            raise ValueError("normalized PCM float samples must be in [-1, 1]")
    else:
        raise ValueError(f"unsupported sample format: {audio_format.sample_format}")

    return samples.reshape(-1, audio_format.channels)


def _pcm16(samples: FloatAudio) -> NDArray[np.int16]:
    scaled = np.clip(samples, -1.0, 1.0)
    scaled *= 32767.0
    return np.rint(scaled, out=scaled).astype("<i2")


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

    if audio_format.sample_format is SampleFormat.PCM_S16LE:
        encoded = _pcm16(audio)
    elif audio_format.sample_format is SampleFormat.PCM_F32LE:
        encoded = np.clip(audio, -1.0, 1.0).astype("<f4", copy=False)
    else:
        raise ValueError(f"unsupported sample format: {audio_format.sample_format}")
    return encoded.tobytes()


def _g711_table(payload_type: int) -> NDArray[np.int16]:
    values = np.arange(256, dtype=np.int32)
    if payload_type == 0:
        code = values ^ 255
        magnitude = (((code & 15) << 3) + 132) << ((code >> 4) & 7)
        samples = np.where(code & 128, 132 - magnitude, magnitude - 132)
    else:
        code = values ^ 85
        segment = (code >> 4) & 7
        magnitude = ((code & 15) << 4) + np.where(segment == 0, 8, 264)
        magnitude <<= np.maximum(segment - 1, 0)
        samples = np.where(code & 128, magnitude, -magnitude)
    return samples.astype("<i2")


def _pcmu_table() -> NDArray[np.uint8]:
    # Index by the unsigned bit pattern of each signed PCM16 sample.
    samples = np.arange(65536, dtype=np.uint16).view(np.int16).astype(np.int32)
    magnitude = np.minimum(np.abs(samples), 32635) + 132
    exponent = np.frexp(magnitude)[1] - 8
    mantissa = (magnitude >> (exponent + 3)) & 15
    codes: NDArray[np.uint8] = (
        ~(np.where(samples < 0, 128, 0) | (exponent << 4) | mantissa)
    ).astype(np.uint8)
    return codes


_G711 = {pt: _g711_table(pt) for pt in (0, 8)}
_PCMU = _pcmu_table()


def decode_g711(payload: bytes, payload_type: int) -> bytes:
    if payload_type not in _G711:
        raise ValueError("unsupported RTP codec")
    return _G711[payload_type][np.frombuffer(payload, dtype=np.uint8)].tobytes()


def encode_pcmu(pcm: bytes) -> bytes:
    indices: NDArray[np.uint16] = np.frombuffer(pcm, dtype="<u2")
    return _PCMU[indices].tobytes()


def encode_pcmu_samples(samples: FloatAudio) -> bytes:
    """Quantize normalized mono resampler output directly into PCMU."""
    indices: NDArray[np.uint16] = _pcm16(samples).view("<u2")
    return _PCMU[indices].tobytes()
