"""Coordinate detected user turns with runtime interruption and frame dispatch."""

from __future__ import annotations

from collections.abc import Awaitable, Callable, Sequence
from time import monotonic

from ..audio.vad import VADResult
from ..frames.control import ControlFrame
from ..telemetry.metrics import MetricRegistry
from .detection import TurnEventType
from .manager import TurnManager

NextSequence = Callable[[str], Awaitable[int | None]]
ProcessFrame = Callable[[str, ControlFrame], Awaitable[object]]
InterruptSession = Callable[[str], Awaitable[object]]


class TurnCoordinator:
    """Coordinate per-session turn state and its runtime-visible side effects."""

    def __init__(
        self,
        metrics: MetricRegistry,
        *,
        next_sequence: NextSequence,
        process_frame: ProcessFrame,
        interrupt_session: InterruptSession,
    ) -> None:
        self._next_sequence = next_sequence
        self._process_frame = process_frame
        self._interrupt_session = interrupt_session
        self._managers: dict[str, TurnManager] = {}
        self._timestamps: dict[str, float] = {}
        self._turn_started_at: dict[str, float] = {}
        self._vad_windows = metrics.counter("runtime_vad_windows_total")
        self._vad_speech = metrics.counter("runtime_vad_speech_windows_total")
        self._interruptions = metrics.counter("runtime_turn_interruptions_total")
        self._turn_duration = metrics.histogram("runtime_turn_duration_seconds")

    async def process(
        self,
        session_id: str,
        detections: Sequence[VADResult],
        sample_rate: int,
        *,
        speech_started: bool = False,
        defer_turn_end: bool = False,
    ) -> int:
        """Apply VAD detections and dispatch turn-boundary side effects.

        When `defer_turn_end` is true, return the number of completed turns
        instead of publishing their end controls. The caller must publish those
        controls after forwarding the audio chunk that produced the detections.
        Speech-start interruption remains immediate so active output is stopped
        before the new microphone audio is processed.
        """
        self._vad_windows.increment(len(detections))
        self._vad_speech.increment(sum(1 for item in detections if item.is_speech))

        manager = self._managers.setdefault(session_id, TurnManager())
        window_samples = {8000: 256, 16000: 512}[sample_rate]
        window_duration = window_samples / sample_rate
        timestamp = max(monotonic(), self._timestamps.get(session_id, 0.0))
        completed_turns = 0

        if speech_started:
            timestamp = max(monotonic(), self._timestamps.get(session_id, 0.0))
            manager.update_speech(True, timestamp)
            self._timestamps[session_id] = timestamp
            self._turn_started_at.setdefault(session_id, timestamp)
            await self._interrupt(session_id)

        for detection in detections:
            timestamp = max(
                timestamp,
                self._timestamps.get(session_id, timestamp) + window_duration,
            )
            self._timestamps[session_id] = timestamp
            events = manager.update_speech(detection.is_speech, timestamp)

            for event in events:
                if event.type is TurnEventType.STARTED:
                    self._turn_started_at[session_id] = event.timestamp
                    if not speech_started:
                        await self._interrupt(session_id)
                elif event.type is TurnEventType.ENDED:
                    turn_started = self._turn_started_at.pop(session_id, None)
                    if turn_started is not None:
                        self._turn_duration.observe(event.timestamp - turn_started)
                    if defer_turn_end:
                        completed_turns += 1
                    else:
                        await self._dispatch_turn_end(session_id)

        return completed_turns

    async def dispatch_turn_ends(self, session_id: str, count: int) -> None:
        """Publish deferred turn-end controls after their audio frames."""
        for _ in range(count):
            await self._dispatch_turn_end(session_id)

    async def _dispatch_turn_end(self, session_id: str) -> None:
        sequence = await self._next_sequence(session_id)
        if sequence is None:
            return
        await self._process_frame(
            session_id,
            ControlFrame(
                session_id=session_id,
                sequence=sequence,
                action="user_turn_ended",
            ),
        )

    async def remove_session(self, session_id: str) -> None:
        """Release turn state for a closed session."""
        self._managers.pop(session_id, None)
        self._timestamps.pop(session_id, None)
        self._turn_started_at.pop(session_id, None)

    async def close(self) -> None:
        """Release all per-session turn state."""
        self._managers.clear()
        self._timestamps.clear()
        self._turn_started_at.clear()

    async def _interrupt(self, session_id: str) -> None:
        """Cancel active response work and publish the interruption to the runtime."""
        self._interruptions.increment()
        await self._interrupt_session(session_id)
