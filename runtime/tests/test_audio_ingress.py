"""Integration tests for audio ingress and turn-control ordering."""

import asyncio

from runtime.audio.ingress import AudioIngress
from runtime.audio.input import AudioInput, AudioInputChunk
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.telemetry.metrics import MetricRegistry
from runtime.turns.coordinator import TurnCoordinator


class FakeAudioProcessor:
    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        if data == b"speech":
            detections = (VADResult(0.99, True),)
        else:
            detections = tuple(VADResult(0.01, False) for _ in range(16))
        return AudioChunkResult(
            pcm=data,
            sample_rate=16000,
            channels=1,
            vad=detections,
        )

    async def remove_session(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        return None


def test_audio_ingress_forwards_final_audio_before_turn_end_control() -> None:
    async def scenario() -> None:
        events: list[str] = []
        sequence = 0
        metrics = MetricRegistry()

        async def next_sequence(session_id: str) -> int:
            nonlocal sequence
            current = sequence
            sequence += 1
            return current

        async def process_frame(
            session_id: str,
            frame: AudioFrame | ControlFrame,
        ) -> None:
            if isinstance(frame, AudioFrame):
                events.append("audio")
            else:
                events.append(frame.action)

        async def interrupt_session(session_id: str) -> None:
            events.append("interrupt")

        async def session_active(session_id: str) -> bool:
            return True

        coordinator = TurnCoordinator(
            metrics,
            next_sequence=next_sequence,
            process_frame=process_frame,
            interrupt_session=interrupt_session,
        )
        audio_input = AudioInput(FakeAudioProcessor())  # type: ignore[arg-type]
        ingress = AudioIngress(
            audio_input,
            metrics,
            session_active=session_active,
            next_sequence=next_sequence,
            process_frame=process_frame,
            turn_coordinator=coordinator,
        )

        await ingress._process_chunk(AudioInputChunk("call-1", b"speech"))
        await ingress._process_chunk(AudioInputChunk("call-1", b"silence"))

        assert events == [
            "interrupt",
            "audio",
            "audio",
            "user_turn_ended",
        ]

        await ingress.close()

    asyncio.run(scenario())
