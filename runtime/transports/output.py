from __future__ import annotations

import asyncio

import numpy as np

from ..audio.codecs import (
    PACKET_SAMPLES,
    TELEPHONY_RATE,
    AudioFormat,
    decode_pcm,
    encode_pcmu,
    encode_pcmu_samples,
)
from ..audio.resampling import StreamingResampler
from ..frames.audio import AudioFrame
from .input import AudioInput


class AudioPlayback:
    """Own one leg's resampler, partial packet and bounded playout queue."""

    def __init__(self, session_id: str, source: AudioInput) -> None:
        self.session_id = session_id
        self.source = source
        self.sent_samples = 0
        self.playing = False
        self.outgoing: asyncio.Queue[bytes] = asyncio.Queue(50)
        self._resampler: StreamingResampler | None = None
        self._pending = b""
        self._writer: asyncio.Task[object] | None = None

    async def output(self, frame: AudioFrame) -> None:
        if frame.session_id != self.session_id or frame.channels != 1:
            raise ValueError("unexpected audio frame")
        if len(frame.data) % 2:
            raise ValueError("incomplete PCM16 sample")
        if not frame.data:
            return
        if self._resampler is None:
            self._resampler = StreamingResampler(frame.sample_rate, TELEPHONY_RATE, quality="LQ")
        elif self._resampler.input_rate != frame.sample_rate:
            raise ValueError("sample rate changed during a response")
        await self._write(self._resampler, frame.data, final=False)

    async def finish(self, session_id: str) -> None:
        """Drain the response filter and pad only the last partial packet."""
        if session_id == self.session_id and self._resampler is not None:
            await self._write(self._resampler, b"", final=True)

    @staticmethod
    def _convert(stream: StreamingResampler, data: bytes, final: bool) -> bytes:
        samples = (
            decode_pcm(data, AudioFormat(stream.input_rate))
            if data
            else np.empty(0, dtype=np.float32)
        )
        converted = stream.process(samples, final=final)
        return encode_pcmu_samples(converted)

    async def _write(self, stream: StreamingResampler, data: bytes, *, final: bool) -> None:
        if self._writer is not None:
            raise RuntimeError("concurrent writes on one media leg")
        self._writer = asyncio.current_task()
        try:
            if stream.input_rate == TELEPHONY_RATE:
                converted = encode_pcmu(data)
            else:
                converted = await self.source.output_pool.run(self._convert, stream, data, final)
            payload = self._pending + converted
            if final:
                payload += b"\xff" * (-len(payload) % PACKET_SAMPLES)
            complete = len(payload) - len(payload) % PACKET_SAMPLES
            self._pending = payload[complete:]
            for start in range(0, complete, PACKET_SAMPLES):
                await self.outgoing.put(payload[start : start + PACKET_SAMPLES])
            if final:
                self._resampler = None
                if self.outgoing.empty():
                    self.playing = False
        except BaseException:
            self.playing = False
            # Discard the filter even if its native thread is still unwinding.
            self._resampler = None
            self._pending = b""
            raise
        finally:
            self._writer = None

    @property
    def pending(self) -> bool:
        return self._resampler is not None or not self.outgoing.empty()

    @property
    def underrun(self) -> bool:
        return self.playing and self._resampler is not None and self.outgoing.empty()

    def discard(self) -> None:
        """Fence queued packets immediately, before awaiting provider cleanup."""
        self.playing = False
        self._resampler = None
        self._pending = b""
        while not self.outgoing.empty():
            self.outgoing.get_nowait()
            self.outgoing.task_done()

    async def flush(self, session_id: str) -> None:
        if session_id != self.session_id:
            return
        writer = self._writer
        if writer and not writer.cancelling():
            writer.cancel()
        self.discard()
        if writer:
            await asyncio.gather(writer, return_exceptions=True)
