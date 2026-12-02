"""Tests for the canonical runtime audio-to-audio composition."""

import asyncio
from collections.abc import AsyncIterator

from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.audio.input import AudioInput
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.pipeline.voice import build_voice_pipeline
from runtime.processors.contracts import TranscriptEvent
from runtime.runtime import Runtime
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class FakeStreamingAudioProcessor:
    def __init__(self) -> None:
        self.calls: list[tuple[str, bytes]] = []

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        self.calls.append((session_id, data))
        detections = (
            (VADResult(0.99, True),)
            if data == b"speech"
            else tuple(VADResult(0.01, False) for _ in range(16))
        )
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


class FakeRecognizer:
    async def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        assert sample_rate == 16000
        assert channels == 1
        chunks = [chunk async for chunk in audio]
        assert b"".join(chunks) == b"speechsilence"
        yield TranscriptEvent(
            text="What is the weather?",
            is_final=True,
            speech_final=True,
        )


class FakeModel:
    async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
        assert prompt == "What is the weather?"
        assert session_id == "call-1"
        assert agent_id == "agent-1"
        return "It is sunny."


class FakeSynthesizer:
    async def synthesize(self, text: str, *, session_id: str, sequence: int) -> AudioFrame:
        assert text == "It is sunny."
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"assistant-audio",
            sample_rate=24000,
            channels=1,
        )


def test_runtime_audio_ingress_uses_one_vad_pass_and_returns_audio() -> None:
    async def scenario() -> None:
        delivered: list[AudioFrame] = []
        processor = FakeStreamingAudioProcessor()
        audio_input = AudioInput(processor)  # type: ignore[arg-type]

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)

        pipeline = build_voice_pipeline(
            FakeRecognizer(),
            FakeModel(),
            FakeSynthesizer(),
            output,
        )
        runtime = Runtime(WorkerPool((Worker("audio-pipeline-worker"),)))
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-1", name="Test agent"))
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("call-1", agent.agent_id)

        try:
            await audio_input.submit(session.session_id, b"speech")
            await audio_input.submit(session.session_id, b"silence")
            await asyncio.wait_for(audio_input.join(), timeout=1.0)

            assert processor.calls == [
                ("call-1", b"speech"),
                ("call-1", b"silence"),
            ]
            assert len(delivered) == 1
            assert delivered[0].data == b"assistant-audio"
            assert delivered[0].sample_rate == 24000
            assert runtime.metrics.counter("runtime_vad_windows_total").value == 17
            assert runtime.metrics.counter("runtime_vad_speech_windows_total").value == 1
            assert runtime.metrics.counter("runtime_audio_ingress_chunks_total").value == 2
        finally:
            await runtime.close()

    asyncio.run(scenario())
