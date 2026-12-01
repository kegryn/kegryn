"""Per-session streaming audio normalization and speech detection."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass

import numpy as np
from numpy.typing import NDArray

from .codecs import decode_pcm, encode_pcm
from .formats import AudioFormat, SampleFormat
from .resampling import StreamingResampler
from .vad import SileroVAD, VADResult

FloatAudio = NDArray[np.float32]


@dataclass(frozen=True, slots=True)
class AudioChunkResult:
    """Normalized audio and VAD windows produced from one input chunk."""

    pcm: bytes
    sample_rate: int
    channels: int
    vad: tuple[VADResult, ...]


@dataclass(slots=True)
class _StreamState:
    source_format: AudioFormat
    resampler: StreamingResampler
    lock: asyncio.Lock


class StreamingAudioProcessor:
    """Decode, downmix, resample, and run VAD with isolated state per session."""

    def __init__(
        self,
        vad: SileroVAD,
        *,
        source_format: AudioFormat | None = None,
        target_sample_rate: int = 16000,
    ) -> None:
        if target_sample_rate not in (8000, 16000):
            raise ValueError("target_sample_rate must be 8000 or 16000")
        self.vad = vad
        self.source_format = source_format or AudioFormat(16000, 1, SampleFormat.PCM_S16LE)
        self.target_sample_rate = target_sample_rate
        self._streams: dict[str, _StreamState] = {}
        self._lock = asyncio.Lock()

    async def _get_stream(self, session_id: str) -> _StreamState:
        async with self._lock:
            current = self._streams.get(session_id)
            if current is None:
                current = _StreamState(
                    self.source_format,
                    StreamingResampler(self.source_format.sample_rate, self.target_sample_rate),
                    asyncio.Lock(),
                )
                self._streams[session_id] = current
            return current

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        if not session_id:
            raise ValueError("session_id must not be empty")
        if len(data) > 1_048_576:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        state = await self._get_stream(session_id)
        async with state.lock:
            decoded = decode_pcm(data, state.source_format)
            mono = (
                decoded.mean(axis=1, keepdims=True)
                if state.source_format.channels == 2
                else decoded
            )
            resampled = await asyncio.to_thread(state.resampler.process, mono)
            detections = await self.vad.process(
                session_id, resampled[:, 0], self.target_sample_rate
            )
            output_format = AudioFormat(self.target_sample_rate, 1, SampleFormat.PCM_S16LE)
            return AudioChunkResult(
                encode_pcm(resampled, output_format), self.target_sample_rate, 1, tuple(detections)
            )

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        """Emit the resampler tail for a finished turn and start a fresh stream.

        The returned audio is the resampler's filter tail, not new input, so it is
        not re-analysed by VAD. Returns None when no stream exists or the stream
        had nothing buffered.
        """
        async with self._lock:
            state = self._streams.get(session_id)
        if state is None:
            return None

        async with state.lock:
            tail = await asyncio.to_thread(
                state.resampler.process, np.zeros((0, 1), dtype=np.float32), final=True
            )
            state.resampler.reset()

        if tail.size == 0:
            return None
        output_format = AudioFormat(self.target_sample_rate, 1, SampleFormat.PCM_S16LE)
        return AudioChunkResult(encode_pcm(tail, output_format), self.target_sample_rate, 1, ())

    async def remove_session(self, session_id: str) -> None:
        async with self._lock:
            state = self._streams.pop(session_id, None)
        if state is not None:
            await self.vad.reset(session_id)

    async def close(self) -> None:
        async with self._lock:
            session_ids = tuple(self._streams)
            self._streams.clear()
        await asyncio.gather(*(self.vad.reset(item) for item in session_ids))
        await self.vad.close()
