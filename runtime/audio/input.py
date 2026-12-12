"""Bounded asynchronous audio ingress."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass

from ..telemetry.metrics import Gauge, MetricRegistry
from .streaming import AudioChunkResult, StreamingAudioProcessor


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes
    speech_started: bool = False


class AudioQueue:
    """One FIFO with cancellable backpressure on Python 3.12."""

    def __init__(self, capacity: int, depth: Gauge) -> None:
        self.chunks: asyncio.Queue[AudioInputChunk] = asyncio.Queue(capacity)
        self.depth = depth
        self.space = asyncio.Event()
        self.closed = False

    async def put(self, chunk: AudioInputChunk) -> None:
        while self.chunks.full() and not self.closed:
            self.space.clear()
            await self.space.wait()
        if self.closed:
            raise RuntimeError("audio input is closed")
        self.put_nowait(chunk)

    def put_nowait(self, chunk: AudioInputChunk) -> None:
        self.chunks.put_nowait(chunk)
        self.depth.add(1)

    async def get(self) -> AudioInputChunk:
        chunk = await self.chunks.get()
        self.depth.add(-1)
        self.space.set()
        return chunk

    def discard(self) -> int:
        count = self.chunks.qsize()
        for _ in range(count):
            self.chunks.get_nowait()
            self.chunks.task_done()
        self.depth.add(-count)
        self.space.set()
        return count


class AudioInput:
    """Route audio to a standalone FIFO or one bounded FIFO per admitted call."""

    def __init__(self, processor: StreamingAudioProcessor, *, max_queue_size: int = 32) -> None:
        if max_queue_size <= 0:
            raise ValueError("max_queue_size must be positive")
        self.processor = processor
        self._capacity = max_queue_size
        self._configure_metrics(MetricRegistry())
        self._default = AudioQueue(max_queue_size, self._depth)
        self._queues: dict[str, AudioQueue] = {}
        self._session_mode = False
        self._closed = False

    def _configure_metrics(self, metrics: MetricRegistry) -> None:
        self._depth = metrics.gauge("runtime_audio_queue_depth")
        self._backpressure = metrics.counter("runtime_audio_backpressure_events_total")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")

    @property
    def backpressure_count(self) -> int:
        return int(self._backpressure.value)

    @property
    def discarded_count(self) -> int:
        return int(self._discarded.value)

    def bind_sessions(self, metrics: MetricRegistry) -> None:
        if self._closed or self.queue_depth or self._session_mode:
            raise RuntimeError("audio input must be idle before attaching")
        self._configure_metrics(metrics)
        self._session_mode = True

    def open_session(self, session_id: str) -> AudioQueue:
        queue = AudioQueue(self._capacity, self._depth)
        self._queues[session_id] = queue
        return queue

    def close_session(self, session_id: str) -> None:
        queue = self._queues.pop(session_id, None)
        if queue is not None:
            queue.closed = True
            self._discarded.increment(queue.discard())

    @property
    def queue_depth(self) -> int:
        return int(self._depth.value)

    def _target(self, session_id: str, data: bytes) -> AudioQueue | None:
        if not session_id or not data:
            raise ValueError("session_id and audio data must not be empty")
        if len(data) > 1_048_576:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        if self._closed:
            raise RuntimeError("audio input is closed")
        queue = self._queues.get(session_id) if self._session_mode else self._default
        if queue is None:
            self._discarded.increment()
        elif queue.chunks.full():
            self._backpressure.increment()
        return queue

    async def submit(self, session_id: str, data: bytes, *, speech_started: bool = False) -> None:
        queue = self._target(session_id, data)
        if queue is not None:
            await queue.put(AudioInputChunk(session_id, data, speech_started))

    def try_submit(self, session_id: str, data: bytes) -> bool:
        """Keep RTP playout on schedule when this call falls behind."""
        queue = self._target(session_id, data)
        if queue is None:
            return False
        if queue.chunks.full():
            self._discarded.increment()
            return False
        queue.put_nowait(AudioInputChunk(session_id, data))
        return True

    async def receive_raw(self) -> AudioInputChunk:
        return await self._default.get()

    def task_done(self) -> None:
        self._default.chunks.task_done()

    async def receive(self) -> tuple[AudioInputChunk, AudioChunkResult]:
        chunk = await self.receive_raw()
        try:
            return chunk, await self.processor.process(chunk.session_id, chunk.data)
        finally:
            self.task_done()

    async def close(self) -> int:
        self._closed = self._default.closed = True
        for queue in self._queues.values():
            queue.closed = True
        return self.discard_pending()

    def discard_pending(self) -> int:
        discarded = self._default.discard() + sum(q.discard() for q in self._queues.values())
        self._discarded.increment(discarded)
        return discarded

    async def join(self) -> None:
        await self._default.chunks.join()
        await asyncio.gather(*(q.chunks.join() for q in self._queues.values()))
