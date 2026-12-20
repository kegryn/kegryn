"""Integration tests for audio ingress and turn-control ordering."""

import asyncio
from collections.abc import Callable

import pytest
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.telemetry.metrics import MetricRegistry
from runtime.transports.input import AudioIngress, AudioInput


class FakeAudioProcessor:
    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        if data == b"speech":
            detections = (VADResult(0.99, True),) * 3
        else:
            detections = tuple(VADResult(0.01, False) for _ in range(10))
        return AudioChunkResult(
            pcm=(b"s" if data == b"speech" else b"q") * (1024 * len(detections)),
            sample_rate=16000,
            channels=1,
            vad=detections,
        )

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        raise AssertionError("resampler must remain continuous across turns")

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
                events.append(frame.data.decode())
            else:
                events.append(frame.action)

        async def interrupt_session(session_id: str) -> None:
            events.append("interrupt")

        async def session_active(session_id: str) -> bool:
            return True

        audio_input = AudioInput(FakeAudioProcessor())  # type: ignore[arg-type]
        ingress = AudioIngress(
            audio_input,
            metrics,
            session_active=session_active,
            process_next_frame=process_next_frame,
            interrupt_session=interrupt_session,
        )

        ingress.add_session("call-1")
        await audio_input.submit("call-1", b"speech")
        await audio_input.submit("call-1", b"silence")
        await asyncio.wait_for(audio_input.join(), 1)
        await ingress.stop_accepting()

        assert metrics.counter("runtime_vad_windows_total").value == 13
        assert metrics.counter("runtime_vad_speech_windows_total").value == 3
        assert metrics.counter("runtime_turn_interruptions_total").value == 1
        assert metrics.histogram("runtime_turn_duration_seconds").snapshot().count == 1
        assert events == [
            "interrupt",
            "s" * 3072,
            "q" * 10240,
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

        audio_input = AudioInput(FakeAudioProcessor())  # type: ignore[arg-type]
        ingress = AudioIngress(
            audio_input,
            metrics,
            session_active=session_active,
            process_next_frame=process_next_frame,
            interrupt_session=interrupt_session,
        )

        ingress.add_session("call-interrupt")
        await audio_input.submit("call-interrupt", b"speech")
        await asyncio.wait_for(audio_input.join(), 1)
        await ingress.stop_accepting()

        assert [frame.sequence for frame in frames] == [0, 1]
        assert isinstance(frames[0], ControlFrame)
        assert frames[0].action == "user_turn_started"
        assert isinstance(frames[1], AudioFrame)
        assert frames[1].data == b"s" * 3072

        await ingress.close()

    asyncio.run(scenario())


def test_audio_ingress_logs_failure_context_without_audio_or_transcript(
    caplog: pytest.LogCaptureFixture,
) -> None:
    async def scenario() -> None:
        class BrokenAudioProcessor(FakeAudioProcessor):
            async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
                raise ValueError("sensitive transcript must not be logged")

        metrics = MetricRegistry()

        async def process_next_frame(
            session_id: str,
            build_frame: Callable[[int], AudioFrame | ControlFrame],
        ) -> None:
            raise AssertionError("failed preprocessing must not dispatch a frame")

        async def interrupt_session(session_id: str) -> None:
            return None

        async def session_active(session_id: str) -> bool:
            return True

        audio_input = AudioInput(BrokenAudioProcessor())
        ingress = AudioIngress(
            audio_input,
            metrics,
            session_active=session_active,
            process_next_frame=process_next_frame,
            interrupt_session=interrupt_session,
        )
        ingress.add_session("call-diagnostic")
        try:
            await audio_input.submit("call-diagnostic", b"private-audio-payload")
            await asyncio.wait_for(audio_input.join(), timeout=1)
        finally:
            await ingress.stop_accepting()
            await ingress.close()

        record = next(
            record
            for record in caplog.records
            if record.message == "audio ingress discarded a chunk after processing failure"
        )
        assert getattr(record, "session_id") == "call-diagnostic"
        assert getattr(record, "error_type") == "ValueError"
        assert "private-audio-payload" not in caplog.text
        assert "sensitive transcript" not in caplog.text
        assert metrics.counter("runtime_audio_ingress_failures_total").value == 1

    asyncio.run(scenario())


def test_conversational_idle_during_transmission_pause():
    async def scenario():
        frames = []
        notified = asyncio.Event()

        async def dispatch(sid, build):
            frames.append(build(len(frames)))
            notified.set()

        async def active(sid):
            return True

        source = AudioInput(FakeAudioProcessor())
        metrics = MetricRegistry()
        ingress = AudioIngress(
            source,
            metrics,
            session_active=active,
            process_next_frame=dispatch,
            interrupt_session=active,
        )
        turn = ingress.add_session("quiet")
        turn.idle.seconds = 0.02
        try:
            await source.submit("quiet", b"silence")
            await asyncio.wait_for(notified.wait(), 1)
            await source.submit("quiet", b"silence")
            await source.join()
            await asyncio.sleep(0.05)
            assert [f.action for f in frames] == ["conversation_idle"]
            assert metrics.counter("runtime_conversation_idle_total").value == 1
        finally:
            await ingress.stop_accepting()
            await ingress.close()

    asyncio.run(scenario())
