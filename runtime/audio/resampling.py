"""Stateful streaming resampling backed by libsoxr."""

from __future__ import annotations

import numpy as np
import soxr  # type: ignore[import-untyped]

from .codecs import FloatAudio

SOXR_QUALITIES = frozenset({"QQ", "LQ", "MQ", "HQ", "VHQ"})


class StreamingResampler:
    """A stateful resampler; keep one instance per audio stream."""

    def __init__(
        self, input_rate: int, output_rate: int, channels: int = 1, quality: str = "HQ"
    ) -> None:
        if input_rate <= 0 or output_rate <= 0 or channels <= 0:
            raise ValueError("sample rates and channels must be positive")
        self.input_rate = input_rate
        self.output_rate = output_rate
        self.channels = channels
        self.quality = quality
        self._closed = False
        self._stream = (
            None
            if input_rate == output_rate
            else soxr.ResampleStream(
                input_rate, output_rate, channels, dtype="float32", quality=quality
            )
        )

    def process(self, samples: FloatAudio, *, final: bool = False) -> FloatAudio:
        if self._closed:
            raise RuntimeError("resampler is closed")
        audio = np.asarray(samples, dtype=np.float32)
        if audio.ndim == 1:
            audio = audio.reshape(-1, 1)
        if audio.ndim != 2 or audio.shape[1] != self.channels:
            raise ValueError("audio shape does not match resampler channel count")
        if not np.isfinite(audio).all():
            raise ValueError("audio contains non-finite samples")
        output = (
            audio.copy() if self._stream is None else self._stream.resample_chunk(audio, last=final)
        )
        if final:
            self._closed = True
        output = np.asarray(output, dtype=np.float32).reshape(-1, self.channels)
        if not np.isfinite(output).all():
            raise ValueError("resampler produced non-finite audio")
        # Band-limited interpolation can overshoot full scale on valid PCM.
        return np.clip(output, -1.0, 1.0, out=output)
