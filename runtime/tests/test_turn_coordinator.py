"""Tests for runtime turn coordination side effects."""

import asyncio

from runtime.audio.vad import VADResult
from runtime.telemetry.metrics import MetricRegistry
from runtime.turns.coordinator import TurnCoordinator


def test_turn_coordinator_interrupts_once_and_dispatches_turn_end() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        interruptions: list[str] = []
        frames = []
        sequence = 0

        async def next_sequence(session_id: str) -> int:
            nonlocal sequence
            current = sequence
            sequence += 1
            return current

        async def process_frame(session_id: str, frame: object) -> None:
            frames.append(frame)

        async def interrupt_session(session_id: str) -> None:
            interruptions.append(session_id)

        coordinator = TurnCoordinator(
            metrics,
            next_sequence=next_sequence,
            process_frame=process_frame,
            interrupt_session=interrupt_session,
        )

        await coordinator.process(
            "call-turn",
            (VADResult(0.99, True),),
            16000,
        )

        for _ in range(16):
            await coordinator.process(
                "call-turn",
                (VADResult(0.01, False),),
                16000,
            )

        assert interruptions == ["call-turn"]
        assert len(frames) == 1
        assert getattr(frames[0], "action") == "user_turn_ended"
        assert getattr(frames[0], "sequence") == 0
        assert metrics.counter("runtime_vad_windows_total").value == 17
        assert metrics.counter("runtime_vad_speech_windows_total").value == 1
        assert metrics.counter("runtime_turn_interruptions_total").value == 1
        assert metrics.histogram("runtime_turn_duration_seconds").snapshot().count == 1

        await coordinator.close()

    asyncio.run(scenario())


def test_upstream_speech_start_does_not_duplicate_vad_interruption() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        interruptions: list[str] = []

        async def next_sequence(session_id: str) -> int:
            return 0

        async def process_frame(session_id: str, frame: object) -> None:
            return None

        async def interrupt_session(session_id: str) -> None:
            interruptions.append(session_id)

        coordinator = TurnCoordinator(
            metrics,
            next_sequence=next_sequence,
            process_frame=process_frame,
            interrupt_session=interrupt_session,
        )

        await coordinator.process(
            "call-upstream-start",
            (VADResult(0.99, True),),
            16000,
            speech_started=True,
        )

        assert interruptions == ["call-upstream-start"]
        assert metrics.counter("runtime_turn_interruptions_total").value == 1

    asyncio.run(scenario())


def test_turn_end_can_be_deferred_until_audio_frame_is_dispatched() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        dispatched: list[str] = []
        sequence = 0

        async def next_sequence(session_id: str) -> int:
            nonlocal sequence
            current = sequence
            sequence += 1
            return current

        async def process_frame(session_id: str, frame: object) -> None:
            dispatched.append(getattr(frame, "action", "audio"))

        async def interrupt_session(session_id: str) -> None:
            return None

        coordinator = TurnCoordinator(
            metrics,
            next_sequence=next_sequence,
            process_frame=process_frame,
            interrupt_session=interrupt_session,
        )

        await coordinator.process(
            "call-order",
            (VADResult(0.99, True),),
            16000,
        )
        completed_turns = 0
        for _ in range(16):
            completed_turns += await coordinator.process(
                "call-order",
                (VADResult(0.01, False),),
                16000,
                defer_turn_end=True,
            )

        assert completed_turns == 1
        assert dispatched == []

        dispatched.append("audio")
        await coordinator.dispatch_turn_ends("call-order", completed_turns)

        assert dispatched == ["audio", "user_turn_ended"]

    asyncio.run(scenario())
