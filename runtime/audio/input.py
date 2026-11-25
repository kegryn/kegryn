"""Bounded asynchronous audio ingress."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass

from .streaming import AudioChunkResult, StreamingAudioProcessor


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes


class AudioInput:
    """Bounded ingress queue that applies backpressure instead of dropping audio."""

    def __init__(self, processor: StreamingAudioProcessor, *, max_queue_size: int = 32) -> None:
        if max_queue_size <= 0:
            raise ValueError("max_queue_size must be positive")
        self.processor = processor
        self._queue: asyncio.Queue[AudioInputChunk] = asyncio.Queue(maxsize=max_queue_size)

    async def submit(self, session_id: str, data: bytes) -> None:
        if not session_id or not data:
            raise ValueError("session_id and audio data must not be empty")
        if len(data) > 1_048_576:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        await self._queue.put(AudioInputChunk(session_id, data))

    async def receive_raw(self) -> AudioInputChunk:
        """Receive one unprocessed chunk for dispatch through the runtime pipeline."""
        return await self._queue.get()

    def task_done(self) -> None:
        """Mark a raw chunk as processed by the runtime dispatcher."""
        self._queue.task_done()

    async def receive(self) -> tuple[AudioInputChunk, AudioChunkResult]:
        chunk = await self._queue.get()
        try:
            return chunk, await self.processor.process(chunk.session_id, chunk.data)
        finally:
            self._queue.task_done()

    def discard_pending(self) -> int:
        """Discard queued chunks after runtime admission has stopped."""
        discarded = 0
        while True:
            try:
                self._queue.get_nowait()
            except asyncio.QueueEmpty:
                return discarded
            else:
                self._queue.task_done()
                discarded += 1

    async def join(self) -> None:
        await self._queue.join()
