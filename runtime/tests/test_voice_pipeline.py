"""Tests for the composed streaming voice pipeline."""

import asyncio

from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.voice import build_voice_pipeline


class FakeAudio:
    source_format = type("Format", (), {"sample_rate": 16000, "channels": 1})()

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        return AudioChunkResult(
            pcm=data,
            sample_rate=16000,
            channels=1,
            vad=(VADResult(0.0, False),),
        )

    async def remove_session(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        return None


class FakeRecognizer:
    async def transcribe(
        self, audio: bytes, *, sample_rate: int, channels: int
    ) -> str:
        assert audio == b"microphone"
        assert sample_rate == 16000
        assert channels == 1
        return "What is the weather?"


class FakeModel:
    async def generate(
        self, prompt: str, *, session_id: str, agent_id: str
    ) -> str:
        assert prompt == "What is the weather?"
        assert session_id == "call-1"
        assert agent_id == "agent-1"
        return "It is sunny."


class FakeSynthesizer:
    async def synthesize(
        self, text: str, *, session_id: str, sequence: int
    ) -> AudioFrame:
        assert text == "It is sunny."
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"assistant-audio",
            sample_rate=24000,
            channels=1,
        )


def test_voice_pipeline_connects_audio_stt_llm_tts_and_output() -> None:
    async def scenario() -> None:
        delivered: list[AudioFrame] = []

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)

        pipeline = build_voice_pipeline(
            FakeAudio(),  # type: ignore[arg-type]
            FakeRecognizer(),
            FakeModel(),
            FakeSynthesizer(),
            output,
        )
        context = PipelineContext(session_id="call-1", agent_id="agent-1")

        audio = AudioFrame(
            session_id="call-1",
            sequence=1,
            data=b"microphone",
            sample_rate=16000,
            channels=1,
        )
        await pipeline.process(audio, context)

        turn_end = ControlFrame(
            session_id="call-1",
            sequence=2,
            action="user_turn_ended",
        )
        result = await pipeline.process(turn_end, context)

        assert len(delivered) == 1
        assert delivered[0].data == b"assistant-audio"
        assert any(
            isinstance(frame, AudioFrame) and frame.data == b"assistant-audio"
            for frame in result
        )
        await pipeline.on_session_end("call-1")
        await pipeline.close()

    asyncio.run(scenario())


def test_pipeline_rejects_frames_from_another_session() -> None:
    async def scenario() -> None:
        pipeline = build_voice_pipeline(
            FakeAudio(),  # type: ignore[arg-type]
            FakeRecognizer(),
            FakeModel(),
            FakeSynthesizer(),
            lambda frame: asyncio.sleep(0),
        )
        context = PipelineContext(session_id="call-1", agent_id="agent-1")
        frame = AudioFrame(
            session_id="call-2",
            sequence=1,
            data=b"audio",
            sample_rate=16000,
            channels=1,
        )
        try:
            await pipeline.process(frame, context)
        except ValueError as error:
            assert "session IDs" in str(error)
        else:
            raise AssertionError("pipeline accepted a frame from another session")
        await pipeline.close()

    asyncio.run(scenario())
