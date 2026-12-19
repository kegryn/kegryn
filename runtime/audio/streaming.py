"""Per-session streaming audio normalization and speech detection."""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from time import monotonic

import numpy as np

from ..execution import NativePool, supervise
from ..pipeline.contracts import AudioFrame, ControlFrame
from ..telemetry.metrics import Gauge, MetricRegistry
from .codecs import AudioFormat, decode_pcm, encode_pcm
from .resampling import StreamingResampler
from .vad import VAD_WINDOW_SAMPLES, SileroVAD, SpeechConfig, SpeechTurn, VADResult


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
    scratch: np.ndarray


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
        if quality not in {"QQ", "LQ", "MQ", "HQ", "VHQ"}:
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
                    np.empty(320, dtype=np.float32),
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
            decoded = decode_pcm(data, self.source_format, scratch=state.scratch)
            mono = (
                decoded.mean(axis=1, keepdims=True) if self.source_format.channels == 2 else decoded
            )
            if self.source_format.sample_rate == self.target_sample_rate:
                resampled = mono
            elif self.source_format.sample_rate == 8000 and mono.size <= 160:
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
            session_ids = tuple(self._streams)
            self._streams.clear()
        await asyncio.gather(*(self.vad.reset(item) for item in session_ids))
        await asyncio.gather(self._pool.close(), self.vad.close())


@dataclass(frozen=True, slots=True)
class AudioInputChunk:
    session_id: str
    data: bytes
    expires_at: float | None = None
    playing: bool = False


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

    # The default live queue holds 32 frames of 20 ms each.
    LIVE_MAX_AGE = 0.64

    def __init__(
        self,
        processor: StreamingAudioProcessor,
        *,
        max_queue_size: int = 32,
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

    def try_submit(self, session_id: str, data: bytes, *, playing: bool = False) -> bool:
        """Keep RTP playout on schedule when this call falls behind."""
        queue = self._target(session_id, data)
        if queue is None:
            return False
        chunk = AudioInputChunk(session_id, data, monotonic() + self.LIVE_MAX_AGE, playing)
        if queue.chunks.full():
            # Replace the oldest frame without briefly waking join() at zero.
            queue.chunks.get_nowait()
            queue.chunks.put_nowait(chunk)
            queue.chunks.task_done()
            self._discarded.increment()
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
        self._interruptions = metrics.counter("runtime_turn_interruptions_total")
        self._turn_duration = metrics.histogram("runtime_turn_duration_seconds")
        self._failed = metrics.counter("runtime_audio_ingress_failures_total")
        self._chunks = metrics.counter("runtime_audio_ingress_chunks_total")
        self._processing = metrics.histogram("runtime_audio_processing_seconds")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")

        self._tasks: dict[str, asyncio.Task[None]] = {}

    def add_session(self, session_id: str) -> None:
        queue = self._input.open_session(session_id)
        task = supervise(self._run(queue), "audio-ingress", self._metrics)
        self._tasks[session_id] = task

        def finished(done: asyncio.Task[None]) -> None:
            if self._tasks.get(session_id) is done:
                self._tasks.pop(session_id)
                self._input.close_session(session_id)

        task.add_done_callback(finished)

    async def _run(self, queue: AudioQueue) -> None:
        """Consume raw chunks until the owning runtime cancels this task."""
        turn = SpeechTurn(self._input.speech)
        response: asyncio.Task[None] | None = None
        try:
            while True:
                chunk = await queue.get()
                previous = response
                try:
                    if chunk.expires_at is not None and monotonic() >= chunk.expires_at:
                        self._discarded.increment()
                        continue
                    playing = chunk.playing or (response is not None and not response.done())
                    result = await self._process_chunk(chunk)
                    if result is None:
                        continue
                    for pcm, onset, duration in turn.segments(
                        result.pcm, result.vad, result.sample_rate, playing=playing
                    ):
                        if onset:
                            await self._interrupt_session(chunk.session_id)
                            self._interruptions.increment()
                        try:
                            await self._send_audio(chunk.session_id, pcm, result.sample_rate)
                        except Exception as error:
                            # Preserve the boundary even if STT rejected the last audio.
                            self._record_failure(chunk.session_id, error)
                        if duration is None:
                            continue
                        self._turn_duration.observe(duration)
                        if response is not None and not response.done():
                            response.cancel()
                            await asyncio.gather(response, return_exceptions=True)
                        response = asyncio.create_task(self._respond(chunk.session_id))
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

    async def _respond(self, session_id: str) -> None:
        try:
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
