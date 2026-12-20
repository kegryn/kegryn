"""Per-session streaming audio normalization and speech detection."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass

import numpy as np

from ..execution.executor import NativePool
from ..telemetry.metrics import MetricRegistry
from .codecs import PACKET_SAMPLES, TELEPHONY_RATE, AudioFormat, FloatAudio, decode_pcm, encode_pcm
from .resampling import SOXR_QUALITIES, StreamingResampler
from .vad import VAD_WINDOW_SAMPLES, SileroVAD, VADResult

MAX_CHUNK_BYTES = 1_048_576


@dataclass(frozen=True, slots=True)
class AudioChunkResult:
    """Normalized audio and VAD windows produced from one input chunk."""

    pcm: bytes
    sample_rate: int
    channels: int
    vad: tuple[VADResult, ...]


@dataclass(slots=True)
class _StreamState:
    resampler: StreamingResampler
    lock: asyncio.Lock
    scratch: FloatAudio


class StreamingAudioProcessor:
    """Decode, downmix, resample, and run VAD with isolated state per session."""

    def __init__(
        self,
        vad: SileroVAD,
        *,
        source_format: AudioFormat | None = None,
        target_sample_rate: int | None = None,
        quality: str = "HQ",
        metrics: MetricRegistry | None = None,
    ) -> None:
        self.source_format = source_format or AudioFormat(16000)
        if target_sample_rate is None:
            rate = self.source_format.sample_rate
            target_sample_rate = rate if rate in VAD_WINDOW_SAMPLES else 16000
        if target_sample_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("target_sample_rate must be 8000 or 16000")
        if quality not in SOXR_QUALITIES:
            raise ValueError("invalid soxr resampling quality")
        self._pool = NativePool("audio_input", 2, metrics)
        self.quality = quality
        self.vad = vad
        self.target_sample_rate = target_sample_rate
        self.output_format = AudioFormat(target_sample_rate)
        self._closed = False
        self._streams: dict[str, _StreamState] = {}
        self._lock = asyncio.Lock()

    def _new_resampler(self) -> StreamingResampler:
        return StreamingResampler(
            self.source_format.sample_rate, self.target_sample_rate, quality=self.quality
        )

    async def _get_stream(self, session_id: str) -> _StreamState:
        async with self._lock:
            if self._closed:
                raise RuntimeError("audio processor closed")
            current = self._streams.get(session_id)
            if current is None:
                current = _StreamState(
                    self._new_resampler(),
                    asyncio.Lock(),
                    np.empty(2 * PACKET_SAMPLES, dtype=np.float32),
                )
                self._streams[session_id] = current
            return current

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        if not session_id:
            raise ValueError("session_id must not be empty")
        if len(data) > MAX_CHUNK_BYTES:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        state = await self._get_stream(session_id)
        async with state.lock:
            decoded = decode_pcm(data, self.source_format, scratch=state.scratch)
            mono = (
                decoded.mean(axis=1, keepdims=True) if self.source_format.channels == 2 else decoded
            )
            if self.source_format.sample_rate == self.target_sample_rate:
                resampled = mono
            elif self.source_format.sample_rate == TELEPHONY_RATE and mono.size <= PACKET_SAMPLES:
                # One bounded phone packet. Never hand shared scratch to a worker.
                resampled = state.resampler.process(mono)
            else:
                if np.shares_memory(mono, state.scratch):
                    mono = mono.copy()
                try:
                    resampled = await self._pool.run(state.resampler.process, mono)
                except asyncio.CancelledError:
                    # The native worker can outlive this lock. Retire its filter.
                    state.resampler = self._new_resampler()
                    raise
            detections = await self.vad.process(
                session_id, resampled[:, 0], self.target_sample_rate
            )
            pcm = (
                data
                if self.source_format == self.output_format and isinstance(data, bytes)
                else encode_pcm(resampled, self.output_format)
            )
            return AudioChunkResult(pcm, self.target_sample_rate, 1, tuple(detections))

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
            if self.source_format.sample_rate == self.target_sample_rate:
                return None
            stream = state.resampler
            state.resampler = self._new_resampler()
            tail = await self._pool.run(
                stream.process, np.empty((0, 1), dtype=np.float32), final=True
            )

        if tail.size == 0:
            return None
        return AudioChunkResult(
            encode_pcm(tail, self.output_format), self.target_sample_rate, 1, ()
        )

    async def remove_session(self, session_id: str) -> None:
        async with self._lock:
            state = self._streams.pop(session_id, None)
        if state is not None:
            await self.vad.reset(session_id)

    async def close(self) -> None:
        async with self._lock:
            self._closed = True
            self._streams.clear()
        await asyncio.gather(self._pool.close(), self.vad.close())
