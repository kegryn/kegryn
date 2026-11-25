"""Bounded asynchronous audio ingress."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass

from .streaming import AudioChunkResult, StreamingAudioProcessor


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes
    speech_started: bool = False


class AudioInput:
    """Bounded ingress queue that applies backpressure instead of dropping audio."""

    def __init__(self, processor: StreamingAudioProcessor, *, max_queue_size: int = 32) -> None:
        if max_queue_size <= 0:
            raise ValueError("max_queue_size must be positive")
        self.processor = processor
        self._queue: asyncio.Queue[AudioInputChunk] = asyncio.Queue(maxsize=max_queue_size)
        self._closed = False
        self._closed_event = asyncio.Event()

    async def submit(
        self,
        session_id: str,
        data: bytes,
        *,
        speech_started: bool = False,
    ) -> None:
        """Queue audio and optionally signal an upstream speech-start detector."""
        if not session_id or not data:
            raise ValueError("session_id and audio data must not be empty")
        if len(data) > 1_048_576:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        if self._closed:
            raise RuntimeError("audio input is closed")

        put_task = asyncio.create_task(
            self._queue.put(AudioInputChunk(session_id, data, speech_started))
        )
        closed_task = asyncio.create_task(self._closed_event.wait())
        done, pending = await asyncio.wait(
            (put_task, closed_task),
            return_when=asyncio.FIRST_COMPLETED,
        )
        for task in pending:
            task.cancel()
        await asyncio.gather(*pending, return_exceptions=True)
        if closed_task in done and self._closed:
            if not put_task.done():
                put_task.cancel()
                await asyncio.gather(put_task, return_exceptions=True)
            else:
                self.discard_pending()
            raise RuntimeError("audio input is closed")
        await put_task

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

    async def close(self) -> int:
        """Reject future submissions and discard queued chunks."""
        self._closed = True
        self._closed_event.set()
        return self.discard_pending()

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
