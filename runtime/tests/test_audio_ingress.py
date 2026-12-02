"""Integration tests for audio ingress and turn-control ordering."""

import asyncio
from collections.abc import Callable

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

        async def process_next_frame(
            session_id: str,
            build_frame: Callable[[int], AudioFrame | ControlFrame],
        ) -> None:
            nonlocal sequence
            frame = build_frame(sequence)
            sequence += 1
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
            process_next_frame=process_next_frame,
            interrupt_session=interrupt_session,
        )
        audio_input = AudioInput(FakeAudioProcessor())  # type: ignore[arg-type]
        ingress = AudioIngress(
            audio_input,
            metrics,
            session_active=session_active,
            process_next_frame=process_next_frame,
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



def test_speech_start_interrupt_is_admitted_before_ingress_audio() -> None:
    async def scenario() -> None:
        frames: list[AudioFrame | ControlFrame] = []
        sequence = 0
        metrics = MetricRegistry()

        async def process_next_frame(
            session_id: str,
            build_frame: Callable[[int], AudioFrame | ControlFrame],
        ) -> None:
            nonlocal sequence
            frame = build_frame(sequence)
            sequence += 1
            frames.append(frame)

        async def interrupt_session(session_id: str) -> None:
            await process_next_frame(
                session_id,
                lambda value: ControlFrame(
                    session_id=session_id,
                    sequence=value,
                    action="user_turn_started",
                    reason="user_speech",
                ),
            )

        async def session_active(session_id: str) -> bool:
            return True

        coordinator = TurnCoordinator(
            metrics,
            process_next_frame=process_next_frame,
            interrupt_session=interrupt_session,
        )
        ingress = AudioIngress(
            AudioInput(FakeAudioProcessor()),  # type: ignore[arg-type]
            metrics,
            session_active=session_active,
            process_next_frame=process_next_frame,
            turn_coordinator=coordinator,
        )

        await ingress._process_chunk(
            AudioInputChunk("call-interrupt", b"speech", speech_started=True)
        )

        assert [frame.sequence for frame in frames] == [0, 1]
        assert isinstance(frames[0], ControlFrame)
        assert frames[0].action == "user_turn_started"
        assert isinstance(frames[1], AudioFrame)
        assert frames[1].data == b"speech"

        await ingress.close()

    asyncio.run(scenario())
