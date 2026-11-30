"""Coordinate normalized audio ingress, VAD, and session frame dispatch."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable
from time import monotonic

from ..frames.audio import AudioFrame
from ..frames.control import ControlFrame
from ..telemetry.metrics import MetricRegistry
from ..turns.detection import TurnEventType
from ..turns.manager import TurnManager
from .input import AudioInput, AudioInputChunk

SessionActive = Callable[[str], Awaitable[bool]]
NextSequence = Callable[[str], Awaitable[int | None]]
ProcessFrame = Callable[[str, AudioFrame | ControlFrame], Awaitable[object]]
InterruptSession = Callable[[str], Awaitable[object]]


class AudioIngress:
    """Own the audio-ingress loop and its per-session turn-detection state."""

    def __init__(
        self,
        audio_input: AudioInput,
        metrics: MetricRegistry,
        *,
        session_active: SessionActive,
        next_sequence: NextSequence,
        process_frame: ProcessFrame,
        interrupt_session: InterruptSession,
    ) -> None:
        self._input = audio_input
        self._session_active = session_active
        self._next_sequence = next_sequence
        self._process_frame = process_frame
        self._interrupt_session = interrupt_session
        self._turns: dict[str, TurnManager] = {}
        self._timestamps: dict[str, float] = {}
        self._turn_started_at: dict[str, float] = {}
        self._backpressure_seen = 0
        self._failed = metrics.counter("runtime_audio_ingress_failures_total")
        self._chunks = metrics.counter("runtime_audio_ingress_chunks_total")
        self._processing = metrics.histogram("runtime_audio_processing_seconds")
        self._queue_depth = metrics.gauge("runtime_audio_queue_depth")
        self._backpressure = metrics.counter("runtime_audio_backpressure_events_total")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")
        self._vad_windows = metrics.counter("runtime_vad_windows_total")
        self._vad_speech = metrics.counter("runtime_vad_speech_windows_total")
        self._interruptions = metrics.counter("runtime_turn_interruptions_total")
        self._turn_duration = metrics.histogram("runtime_turn_duration_seconds")

    async def run(self) -> None:
        """Consume raw chunks until the owning runtime cancels this task."""
        while True:
            chunk = await self._input.receive_raw()
            self._queue_depth.set(self._input.queue_depth)
            backpressure = self._input.backpressure_count
            if backpressure > self._backpressure_seen:
                self._backpressure.increment(backpressure - self._backpressure_seen)
                self._backpressure_seen = backpressure
            try:
                await self._process_chunk(chunk)
            except asyncio.CancelledError:
                raise
            except Exception:
                self._failed.increment()
                self._discarded.increment()
            finally:
                self._input.task_done()
                self._queue_depth.set(self._input.queue_depth)

    async def remove_session(self, session_id: str) -> None:
        """Release processor and turn-detection state for a closed session."""
        self._turns.pop(session_id, None)
        self._timestamps.pop(session_id, None)
        self._turn_started_at.pop(session_id, None)
        await self._input.processor.remove_session(session_id)

    async def stop_accepting(self) -> None:
        """Close the raw queue and account for chunks discarded during shutdown."""
        await self._input.close()
        self._queue_depth.set(self._input.queue_depth)
        self._discarded.increment(self._input.discarded_count)

    async def close(self) -> None:
        """Close the audio processor and release all remaining turn state."""
        await self._input.processor.close()
        self._turns.clear()
        self._timestamps.clear()
        self._turn_started_at.clear()

    async def _process_chunk(self, chunk: AudioInputChunk) -> None:
        session_id = chunk.session_id
        if not await self._session_active(session_id):
            self._discarded.increment()
            return

        audio_started = monotonic()
        result = await self._input.processor.process(session_id, chunk.data)
        self._chunks.increment()
        self._processing.observe(monotonic() - audio_started)
        self._vad_windows.increment(len(result.vad))
        self._vad_speech.increment(sum(1 for item in result.vad if item.is_speech))

        turn_manager = self._turns.setdefault(session_id, TurnManager())
        window_samples = {8000: 256, 16000: 512}[result.sample_rate]
        window_duration = window_samples / result.sample_rate
        timestamp = max(monotonic(), self._timestamps.get(session_id, 0.0))

        if chunk.speech_started:
            timestamp = max(monotonic(), self._timestamps.get(session_id, 0.0))
            turn_manager.update_speech(True, timestamp)
            self._timestamps[session_id] = timestamp
            self._turn_started_at.setdefault(session_id, timestamp)
            self._interruptions.increment()
            await self._interrupt_session(session_id)

        for detection in result.vad:
            timestamp = max(
                timestamp,
                self._timestamps.get(session_id, timestamp) + window_duration,
            )
            self._timestamps[session_id] = timestamp
            events = turn_manager.update_speech(detection.is_speech, timestamp)
            for event in events:
                if event.type is TurnEventType.STARTED:
                    self._turn_started_at[session_id] = timestamp
                    if not chunk.speech_started:
                        self._interruptions.increment()
                        await self._interrupt_session(session_id)
                elif event.type is TurnEventType.ENDED:
                    turn_started = self._turn_started_at.pop(session_id, None)
                    if turn_started is not None:
                        self._turn_duration.observe(timestamp - turn_started)
                    sequence = await self._next_sequence(session_id)
                    if sequence is None:
                        break
                    await self._process_frame(
                        session_id,
                        ControlFrame(
                            session_id=session_id,
                            sequence=sequence,
                            action="user_turn_ended",
                        ),
                    )

        sequence = await self._next_sequence(session_id)
        if sequence is None:
            return
        await self._process_frame(
            session_id,
            AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=result.pcm,
                sample_rate=result.sample_rate,
                channels=result.channels,
            ),
        )
