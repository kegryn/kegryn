"""Voice activity and conversational turn-boundary processor."""

from __future__ import annotations

import time

from ...audio.streaming import StreamingAudioProcessor
from ...frames.audio import AudioFrame
from ...frames.base import Frame
from ...frames.control import ControlFrame
from ...pipeline.context import PipelineContext
from ...turns.detection import TurnEventType
from ...turns.manager import TurnManager
from ..base import Processor


class VADProcessor(Processor):
    """Normalize audio, run VAD, and emit user-turn control frames."""

    _WINDOW_SAMPLES = {8000: 256, 16000: 512}

    def __init__(self, audio: StreamingAudioProcessor) -> None:
        self._audio = audio
        self._turns: dict[str, TurnManager] = {}
        self._last_timestamps: dict[str, float] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, AudioFrame):
            return (frame,)
        if frame.sample_rate != self._audio.source_format.sample_rate:
            raise ValueError("audio frame sample rate does not match configured source format")
        if frame.channels != self._audio.source_format.channels:
            raise ValueError("audio frame channel count does not match configured source format")

        result = await self._audio.process(context.session_id, frame.data)
        turn_manager = self._turns.setdefault(context.session_id, TurnManager())
        events: list[ControlFrame] = []
        turn_ended = False
        window_duration = self._WINDOW_SAMPLES[result.sample_rate] / result.sample_rate
        timestamp = max(
            time.monotonic(),
            self._last_timestamps.get(context.session_id, 0.0),
        )

        for detection in result.vad:
            timestamp = max(
                timestamp,
                self._last_timestamps.get(context.session_id, timestamp) + window_duration,
            )
            self._last_timestamps[context.session_id] = timestamp
            for event in turn_manager.update_speech(detection.is_speech, timestamp):
                if event.type is TurnEventType.STARTED:
                    events.append(
                        ControlFrame(
                            session_id=frame.session_id,
                            sequence=frame.sequence,
                            action="user_turn_started",
                        )
                    )
                elif event.type is TurnEventType.ENDED:
                    turn_ended = True
                    events.append(
                        ControlFrame(
                            session_id=frame.session_id,
                            sequence=frame.sequence,
                            action="user_turn_ended",
                        )
                    )

        normalized = AudioFrame(
            session_id=frame.session_id,
            sequence=frame.sequence,
            data=result.pcm,
            sample_rate=result.sample_rate,
            channels=result.channels,
        )
        if turn_ended:
            # Resampler filter tails are lost otherwise; deliver them as part of
            # the turn's audio, before the turn-ended control frame.
            tail = await self._audio.flush(context.session_id)
            if tail is not None:
                return (
                    normalized,
                    AudioFrame(
                        session_id=frame.session_id,
                        sequence=frame.sequence,
                        data=tail.pcm,
                        sample_rate=tail.sample_rate,
                        channels=tail.channels,
                    ),
                    *events,
                )
        return (normalized, *events)

    async def on_session_end(self, session_id: str) -> None:
        self._turns.pop(session_id, None)
        self._last_timestamps.pop(session_id, None)
        await self._audio.remove_session(session_id)

    async def close(self) -> None:
        self._turns.clear()
        self._last_timestamps.clear()
        await self._audio.close()
