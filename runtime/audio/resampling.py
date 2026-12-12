"""Stateful streaming resampling backed by libsoxr."""

from __future__ import annotations

import numpy as np
import soxr
from numpy.typing import NDArray

FloatAudio = NDArray[np.float32]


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
        self._stream = self._new_stream()
        self._closed = False

    def _new_stream(self):
        if self.input_rate == self.output_rate:
            return None
        return soxr.ResampleStream(
            self.input_rate, self.output_rate, self.channels, dtype="float32", quality=self.quality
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

    def reset(self) -> None:
        """Discard filter history and make this resampler usable again."""
        self._stream = self._new_stream()
        self._closed = False
