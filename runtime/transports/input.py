"""Bounded per-session audio queues and ordered turn dispatch."""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from time import monotonic

from ..audio.codecs import PACKET_MS
from ..audio.streaming import MAX_CHUNK_BYTES, AudioChunkResult, StreamingAudioProcessor
from ..execution.executor import NativePool
from ..execution.tasks import supervise
from ..frames.audio import AudioFrame
from ..frames.control import ControlFrame
from ..telemetry.metrics import Gauge, MetricRegistry
from ..turns.controller import TurnController
from ..turns.detection import SpeechConfig


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes
    expires_at: float | None = None
    playing: bool = False


class AudioQueue:
    """One FIFO with cancellable backpressure on Python 3.12."""

    def __init__(self, capacity: int, depth: Gauge, speech: SpeechConfig) -> None:
        self.turns = TurnController(speech)
        self.chunks: asyncio.Queue[AudioInputChunk] = asyncio.Queue(capacity)
        self.depth = depth
        self.space = asyncio.Event()
        self.closed = False
        self.reliable = 0

    async def put(self, chunk: AudioInputChunk) -> None:
        while self.chunks.full() and not self.closed:
            self.space.clear()
            await self.space.wait()
        if self.closed:
            raise RuntimeError("audio input is closed")
        self.put_nowait(chunk)

    def put_nowait(self, chunk: AudioInputChunk) -> None:
        self.chunks.put_nowait(chunk)
        self.reliable += int(chunk.expires_at is None)
        self.depth.add(1)

    async def get(self) -> AudioInputChunk:
        chunk = await self.chunks.get()
        self.reliable -= int(chunk.expires_at is None)
        self.depth.add(-1)
        self.space.set()
        return chunk

    def discard(self) -> int:
        count = self.chunks.qsize()
        for _ in range(count):
            self.chunks.get_nowait()
            self.chunks.task_done()
        self.reliable = 0
        self.depth.add(-count)
        self.space.set()
        return count


class AudioInput:
    """Route audio to one bounded FIFO per admitted call."""

    # The default live queue holds 32 frames of 20 ms each.
    DEFAULT_QUEUE_SIZE = 32
    LIVE_MAX_AGE = DEFAULT_QUEUE_SIZE * PACKET_MS / 1000

    def __init__(
        self,
        processor: StreamingAudioProcessor,
        *,
        max_queue_size: int = DEFAULT_QUEUE_SIZE,
        speech: SpeechConfig = SpeechConfig(),
    ) -> None:
        if max_queue_size <= 0:
            raise ValueError("max_queue_size must be positive")
        self.processor = processor
        self.speech = speech
        self._capacity = max_queue_size
        self._configure_metrics(MetricRegistry())
        self._queues: dict[str, AudioQueue] = {}
        self._output: NativePool | None = None
        self._bound = False
        self._closed = False

    def _configure_metrics(self, metrics: MetricRegistry) -> None:
        self._metrics = metrics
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
        if self._closed or self._queues or self._bound:
            raise RuntimeError("audio input must be idle before attaching")
        self._configure_metrics(metrics)
        self._bound = True

    def open_session(self, session_id: str) -> AudioQueue:
        if self._closed or session_id in self._queues:
            raise RuntimeError("cannot open audio queue")
        queue = AudioQueue(self._capacity, self._depth, self.speech)
        self._queues[session_id] = queue
        return queue

    def note_playback(self, session_id: str, now: float, *, audible: bool = True) -> None:
        # RTP can keep playing even when the peer suppresses silent packets.
        queue = self._queues.get(session_id)
        if queue is not None:
            turn = queue.turns
            turn.idle.observe(now, busy=True)
            if audible and turn.endpoint_at is not None:
                elapsed = max(0.0, monotonic() - turn.endpoint_at)
                turn.endpoint_at = None
                self._metrics.histogram("runtime_endpoint_to_first_audio_seconds").observe(elapsed)
                self._metrics.histogram("runtime_speech_to_first_audio_seconds").observe(
                    elapsed + turn.trailing_silence
                )

    def close_session(self, session_id: str) -> None:
        queue = self._queues.pop(session_id, None)
        if queue is not None:
            queue.closed = True
            self._discarded.increment(queue.discard())

    @property
    def queue_depth(self) -> int:
        return int(self._depth.value)

    @property
    def pressure(self) -> float:
        return self.queue_depth / (self._capacity * max(1, len(self._queues)))

    def _target(self, session_id: str, data: bytes) -> AudioQueue | None:
        if not session_id or not data:
            raise ValueError("session_id and audio data must not be empty")
        if len(data) > MAX_CHUNK_BYTES:
            raise ValueError("audio chunk exceeds 1 MiB limit")
        if self._closed:
            raise RuntimeError("audio input is closed")
        queue = self._queues.get(session_id)
        if queue is None:
            self._discarded.increment()
        elif queue.chunks.full():
            self._backpressure.increment()
        return queue

    async def submit(self, session_id: str, data: bytes) -> None:
        queue = self._target(session_id, data)
        if queue is not None:
            await queue.put(AudioInputChunk(session_id, data))

    def try_submit(self, session_id: str, data: bytes, *, playing: bool = False) -> bool:
        """Keep RTP playout on schedule when this call falls behind."""
        queue = self._target(session_id, data)
        if queue is None:
            return False
        chunk = AudioInputChunk(session_id, data, monotonic() + self.LIVE_MAX_AGE, playing)
        if queue.chunks.full():
            if queue.reliable:
                # Never evict a producer's awaited submission.
                self._discarded.increment()
                return False
            # Restore headroom in one burst. Enqueue before task_done so a
            # capacity-one queue cannot wake join() while a frame remains.
            count = max(1, self._capacity // 2)
            for _ in range(count):
                queue.chunks.get_nowait()
            queue.put_nowait(chunk)
            for _ in range(count):
                queue.chunks.task_done()
            queue.depth.add(-count)
            if not queue.chunks.full():
                queue.space.set()
            self._discarded.increment(count)
            return True
        queue.put_nowait(chunk)
        return True

    @property
    def output_pool(self) -> NativePool:
        if self._closed:
            raise RuntimeError("audio input is closed")
        if self._output is None:
            self._output = NativePool("audio_output", 2, self._metrics)
        return self._output

    async def close(self) -> int:
        self._closed = True
        for queue in self._queues.values():
            queue.closed = True
        discarded = self.discard_pending()
        if self._output is not None:
            await self._output.close()
        return discarded

    def discard_pending(self) -> int:
        discarded = sum(q.discard() for q in self._queues.values())
        self._discarded.increment(discarded)
        return discarded

    async def join(self) -> None:
        await asyncio.gather(*(q.chunks.join() for q in self._queues.values()))


LOGGER = logging.getLogger(__name__)

SessionActive = Callable[[str], Awaitable[bool]]
ProcessNextFrame = Callable[[str, Callable[[int], AudioFrame | ControlFrame]], Awaitable[object]]


class AudioIngress:
    """Own raw audio consumption, preprocessing, and normalized frame dispatch."""

    def __init__(
        self,
        audio_input: AudioInput,
        metrics: MetricRegistry,
        *,
        session_active: SessionActive,
        process_next_frame: ProcessNextFrame,
        interrupt_session: Callable[[str], Awaitable[object]],
    ) -> None:
        self._metrics = metrics
        audio_input.bind_sessions(metrics)
        self._input = audio_input
        self._session_active = session_active
        self._process_next_frame = process_next_frame
        self._interrupt_session = interrupt_session
        self._vad_windows = metrics.counter("runtime_vad_windows_total")
        self._vad_speech = metrics.counter("runtime_vad_speech_windows_total")
        self._starts = metrics.counter("runtime_turn_starts_total")
        self._turn_duration = metrics.histogram("runtime_turn_duration_seconds")
        self._failed = metrics.counter("runtime_audio_ingress_failures_total")
        self._chunks = metrics.counter("runtime_audio_ingress_chunks_total")
        self._processing = metrics.histogram("runtime_audio_processing_seconds")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")

        self._tasks: dict[str, asyncio.Task[None]] = {}

    def add_session(self, session_id: str) -> TurnController:
        queue = self._input.open_session(session_id)
        task = supervise(self._run(session_id, queue), "audio-ingress", self._metrics)
        self._tasks[session_id] = task

        def finished(done: asyncio.Task[None]) -> None:
            if self._tasks.get(session_id) is done:
                self._tasks.pop(session_id)
                self._input.close_session(session_id)

        task.add_done_callback(finished)
        return queue.turns

    async def _run(self, session_id: str, queue: AudioQueue) -> None:
        """Consume raw chunks until the owning runtime cancels this task."""
        turn = queue.turns
        loop = asyncio.get_running_loop()
        response: asyncio.Task[None] | None = None
        try:
            while True:
                # The same consumer observes quiet RTP and transmission pauses.
                # A playback update may extend the deadline while get() sleeps.
                if turn.idle.poll(loop.time()):
                    if turn.active or (response is not None and not response.done()):
                        turn.idle.observe(loop.time(), busy=True)
                    else:
                        await self._notify_idle(session_id)
                try:
                    deadline = turn.idle.deadline or loop.time() + turn.idle.seconds
                    async with asyncio.timeout_at(deadline):
                        chunk = await queue.get()
                except TimeoutError:
                    continue
                previous = response
                try:
                    if chunk.expires_at is not None and monotonic() >= chunk.expires_at:
                        self._discarded.increment()
                        continue
                    playing = chunk.playing or (response is not None and not response.done())
                    result = await self._process_chunk(chunk)
                    if result is None:
                        continue
                    turn.idle.observe(loop.time(), busy=playing or turn.active)
                    for pcm, onset, duration in turn.segments(
                        result.pcm, result.vad, result.sample_rate, playing=playing
                    ):
                        if onset:
                            turn.idle.observe(loop.time(), busy=True)
                            turn.endpoint_at = None
                            await self._interrupt_session(chunk.session_id)
                            self._starts.increment()
                        try:
                            await self._send_audio(chunk.session_id, pcm, result.sample_rate)
                        except Exception as error:
                            # Preserve the boundary even if STT rejected the last audio.
                            self._record_failure(chunk.session_id, error)
                        if duration is None:
                            continue
                        # The live timestamp precedes queueing and VAD processing.
                        turn.endpoint_at = (
                            chunk.expires_at - self._input.LIVE_MAX_AGE
                            if chunk.expires_at is not None
                            else monotonic()
                        )
                        self._turn_duration.observe(duration)
                        self._metrics.counter(
                            "runtime_turn_endpoints_total", {"reason": turn.end_reason}
                        ).increment()
                        if response is not None and not response.done():
                            response.cancel()
                            await asyncio.gather(response, return_exceptions=True)
                        response = asyncio.create_task(
                            self._respond(chunk.session_id, turn, turn.end_reason)
                        )
                        await asyncio.sleep(0)
                except asyncio.CancelledError:
                    task = asyncio.current_task()
                    if task and task.cancelling():
                        raise
                except Exception as error:
                    self._record_failure(chunk.session_id, error)
                finally:
                    if response is previous or response is None:
                        queue.chunks.task_done()
                    else:
                        response.add_done_callback(lambda _: queue.chunks.task_done())
        finally:
            if response is not None:
                response.cancel()
                await asyncio.gather(response, return_exceptions=True)

    async def _notify_idle(self, session_id: str) -> None:
        self._metrics.counter("runtime_conversation_idle_total").increment()
        try:
            await self._process_next_frame(
                session_id,
                lambda sequence: ControlFrame(session_id, sequence, action="conversation_idle"),
            )
        except Exception as error:
            LOGGER.warning("idle notification failed (%s)", type(error).__name__)

    async def _respond(self, session_id: str, turn: TurnController, reason: str) -> None:
        try:
            await self._process_next_frame(
                session_id,
                lambda sequence: ControlFrame(
                    session_id=session_id,
                    sequence=sequence,
                    action="user_turn_ended",
                    reason=reason,
                ),
            )
        except Exception as error:
            self._record_failure(session_id, error)
        finally:
            turn.idle.observe(asyncio.get_running_loop().time(), busy=True)

    def _record_failure(self, session_id: str, error: Exception) -> None:
        self._failed.increment()
        self._discarded.increment()
        LOGGER.warning(
            "audio ingress discarded a chunk after processing failure",
            extra={"session_id": session_id, "error_type": type(error).__name__},
        )

    async def remove_session(self, session_id: str) -> None:
        """Release processor and turn-coordination state for a closed session."""
        self._input.close_session(session_id)
        task = self._tasks.pop(session_id, None)
        if task:
            task.cancel()
            await asyncio.gather(task, return_exceptions=True)
        await self._input.processor.remove_session(session_id)

    async def stop_accepting(self) -> None:
        """Close the raw queue and account for chunks discarded during shutdown."""
        await self._input.close()
        tasks = tuple(self._tasks.values())
        self._tasks.clear()
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)

    async def close(self) -> None:
        """Close the audio processor."""
        await self._input.processor.close()

    async def _process_chunk(self, chunk: AudioInputChunk) -> AudioChunkResult | None:
        if not await self._session_active(chunk.session_id):
            self._discarded.increment()
            return None

        audio_started = monotonic()
        result = await self._input.processor.process(chunk.session_id, chunk.data)
        self._chunks.increment()
        self._processing.observe(monotonic() - audio_started)
        self._vad_windows.increment(len(result.vad))
        self._vad_speech.increment(sum(d.is_speech for d in result.vad))
        return result

    async def _send_audio(self, session_id: str, pcm: bytes, rate: int) -> None:
        await self._process_next_frame(
            session_id,
            lambda sequence: AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=pcm,
                sample_rate=rate,
                channels=1,
            ),
        )
