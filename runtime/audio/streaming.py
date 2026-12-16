"""Per-session streaming audio normalization and speech detection."""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from time import monotonic
from typing import TypeVar

import numpy as np

from ..pipeline.contracts import AudioFrame, ControlFrame
from ..telemetry.metrics import Gauge, MetricRegistry
from .codecs import AudioFormat, SampleFormat, decode_pcm, encode_pcm
from .resampling import StreamingResampler
from .vad import VAD_WINDOW_SAMPLES, SileroVAD, SpeechTurn, VADResult


_T = TypeVar("_T")


async def _finish_native(job: asyncio.Task[_T]) -> _T:
    """Keep the stream lock until a native operation actually finishes."""
    cancelled = False
    while not job.done():
        try:
            await asyncio.shield(job)
        except asyncio.CancelledError:
            cancelled = True
        except Exception:
            break
    if cancelled:
        if not job.cancelled():
            job.exception()
        raise asyncio.CancelledError
    return job.result()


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
        quality: str = "HQ",
    ) -> None:
        if target_sample_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("target_sample_rate must be 8000 or 16000")
        if quality not in {"QQ", "LQ", "MQ", "HQ", "VHQ"}:
            raise ValueError("invalid soxr resampling quality")
        self.quality = quality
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
                    StreamingResampler(
                        self.source_format.sample_rate,
                        self.target_sample_rate,
                        quality=self.quality,
                    ),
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
            if state.source_format.sample_rate == self.target_sample_rate:
                resampled = mono
            else:
                resampled = await _finish_native(
                    asyncio.create_task(asyncio.to_thread(state.resampler.process, mono))
                )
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
            tail = await _finish_native(
                asyncio.create_task(
                    asyncio.to_thread(
                        state.resampler.process, np.zeros((0, 1), dtype=np.float32), final=True
                    )
                )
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
            async with state.lock:
                await self.vad.reset(session_id)

    async def close(self) -> None:
        async with self._lock:
            session_ids = tuple(self._streams)
            self._streams.clear()
        await asyncio.gather(*(self.vad.reset(item) for item in session_ids))
        await self.vad.close()


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes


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
    """Route audio to one bounded FIFO per admitted call."""

    def __init__(self, processor: StreamingAudioProcessor, *, max_queue_size: int = 32) -> None:
        if max_queue_size <= 0:
            raise ValueError("max_queue_size must be positive")
        self.processor = processor
        self._capacity = max_queue_size
        self._configure_metrics(MetricRegistry())
        self._queues: dict[str, AudioQueue] = {}
        self._bound = False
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
        if self._closed or self._queues or self._bound:
            raise RuntimeError("audio input must be idle before attaching")
        self._configure_metrics(metrics)
        self._bound = True

    def open_session(self, session_id: str) -> AudioQueue:
        if self._closed or session_id in self._queues:
            raise RuntimeError("cannot open audio queue")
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

    async def close(self) -> int:
        self._closed = True
        for queue in self._queues.values():
            queue.closed = True
        return self.discard_pending()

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
        audio_input.bind_sessions(metrics)
        self._input = audio_input
        self._session_active = session_active
        self._process_next_frame = process_next_frame
        self._interrupt_session = interrupt_session
        self._vad_windows = metrics.counter("runtime_vad_windows_total")
        self._vad_speech = metrics.counter("runtime_vad_speech_windows_total")
        self._interruptions = metrics.counter("runtime_turn_interruptions_total")
        self._turn_duration = metrics.histogram("runtime_turn_duration_seconds")
        self._failed = metrics.counter("runtime_audio_ingress_failures_total")
        self._chunks = metrics.counter("runtime_audio_ingress_chunks_total")
        self._processing = metrics.histogram("runtime_audio_processing_seconds")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")

        self._tasks: dict[str, asyncio.Task[None]] = {}

    def add_session(self, session_id: str) -> None:
        queue = self._input.open_session(session_id)
        worker = self._run(queue)
        try:
            task = asyncio.create_task(worker, name=f"audio-{session_id}")
        except BaseException:
            worker.close()
            self._input.close_session(session_id)
            raise
        self._tasks[session_id] = task

    async def _run(self, queue: AudioQueue) -> None:
        """Consume raw chunks until the owning runtime cancels this task."""
        turn = SpeechTurn()
        response: asyncio.Task[None] | None = None
        responses: set[asyncio.Task[None]] = set()
        try:
            while True:
                chunk = await queue.get()
                deferred = False
                try:
                    playing = response is not None and not response.done()
                    turns = await self._process_chunk(chunk, turn, playing)
                    if turns:
                        # Keep VAD running while the pipeline generates a response.
                        response = asyncio.create_task(self._respond(chunk.session_id, turns))
                        responses.add(response)

                        def completed(task: asyncio.Task[None]) -> None:
                            responses.discard(task)
                            queue.chunks.task_done()

                        response.add_done_callback(completed)
                        deferred = True
                        await asyncio.sleep(0)
                except asyncio.CancelledError:
                    task = asyncio.current_task()
                    if task and task.cancelling():
                        raise
                except Exception as error:
                    self._record_failure(chunk.session_id, error)
                finally:
                    if not deferred:
                        queue.chunks.task_done()
        finally:
            pending = tuple(responses)
            for task in pending:
                if not task.cancelling():
                    task.cancel()
            await asyncio.gather(*pending, return_exceptions=True)

    async def _respond(self, session_id: str, turns: int) -> None:
        try:
            for _ in range(turns):
                await self._process_next_frame(
                    session_id,
                    lambda sequence: ControlFrame(
                        session_id=session_id, sequence=sequence, action="user_turn_ended"
                    ),
                )
        except Exception as error:
            self._record_failure(session_id, error)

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

    async def _process_chunk(self, chunk: AudioInputChunk, turn: SpeechTurn, playing: bool) -> int:
        session_id = chunk.session_id
        if not await self._session_active(session_id):
            self._discarded.increment()
            return 0

        audio_started = monotonic()
        result = await self._input.processor.process(session_id, chunk.data)
        self._chunks.increment()
        self._processing.observe(monotonic() - audio_started)

        self._vad_windows.increment(len(result.vad))
        completed_turns = 0
        for detection in result.vad:
            if detection.is_speech:
                self._vad_speech.increment()
                if not turn.active:
                    self._interruptions.increment()
                    await self._interrupt_session(session_id)
            duration = turn.advance(detection, result.sample_rate)
            if duration is not None:
                self._turn_duration.observe(duration)
                completed_turns += 1

        # Keep scoring silence during a response without blocking on its pipeline.
        if playing and not turn.active and not completed_turns:
            return 0
        await self._send_audio(session_id, result)
        if completed_turns:
            tail = await self._input.processor.flush(session_id)
            if tail is not None:
                await self._send_audio(session_id, tail)
        return completed_turns

    async def _send_audio(self, session_id: str, result: AudioChunkResult) -> None:
        if not result.pcm:
            return
        await self._process_next_frame(
            session_id,
            lambda sequence: AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=result.pcm,
                sample_rate=result.sample_rate,
                channels=result.channels,
            ),
        )
