"""Tests for the canonical runtime audio-to-audio composition."""

import asyncio
from collections.abc import AsyncIterator

from runtime.agents.model import Agent, AgentConfig
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.pipeline.pipeline import build_voice_pipeline
from runtime.providers.events import TranscriptEvent
from runtime.runtime import Runtime
from runtime.transports.input import AudioInput


class FakeStreamingAudioProcessor:
    def __init__(self) -> None:
        self.after_noise = asyncio.Event()
        self.calls: list[tuple[str, bytes]] = []

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        if self.calls and self.calls[-1][1] == b"noise":
            self.after_noise.set()
        self.calls.append((session_id, data))
        detections = (
            (VADResult(0.99, True),) * 5
            if data == b"speech"
            else tuple(VADResult(0.01, False) for _ in range(11))
        )
        if data == b"noise":
            detections = (VADResult(0.99, True),) * 4
        return AudioChunkResult(
            pcm=(b"s" if data == b"speech" else b"q") * (1024 * len(detections)),
            sample_rate=16000,
            channels=1,
            vad=detections,
        )

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        return None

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
        turn = b"s" * 5120 + b"q" * 11264
        assert b"".join(chunks) in (turn, b"q" * 5120 + turn)
        yield TranscriptEvent(
            text="What is the weather?",
            is_final=True,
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
        runtime = Runtime()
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
            assert runtime.metrics.counter("runtime_vad_windows_total").value == 16
            assert runtime.metrics.counter("runtime_vad_speech_windows_total").value == 5
            assert runtime.metrics.counter("runtime_audio_ingress_chunks_total").value == 2
        finally:
            await runtime.close()

    asyncio.run(scenario())


def test_microphone_speech_interrupts_turn_response_and_next_turn_completes() -> None:
    async def scenario() -> None:
        started = asyncio.Event()
        cancelled = asyncio.Event()
        delivered: list[bytes] = []

        class SlowFirstModel(FakeModel):
            async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
                if not started.is_set():
                    started.set()
                    try:
                        await asyncio.Event().wait()
                    finally:
                        cancelled.set()
                return await super().generate(prompt, session_id=session_id, agent_id=agent_id)

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame.data)

        processor = FakeStreamingAudioProcessor()
        source = AudioInput(processor)  # type: ignore[arg-type]
        runtime = Runtime()
        runtime.attach_audio_input(source)
        agent = Agent(AgentConfig(agent_id="agent-1", name="Test agent"))
        pipeline = build_voice_pipeline(
            FakeRecognizer(), SlowFirstModel(), FakeSynthesizer(), output
        )
        await runtime.register_agent(agent, pipeline)
        async with runtime:
            await runtime.create_session("call-1", agent.agent_id)
            await source.submit("call-1", b"speech")
            await source.submit("call-1", b"silence")
            await asyncio.wait_for(started.wait(), 1)
            await source.submit("call-1", b"noise")
            await source.submit("call-1", b"silence")
            await asyncio.wait_for(processor.after_noise.wait(), 1)
            assert not cancelled.is_set()
            await source.submit("call-1", b"speech")
            await asyncio.wait_for(cancelled.wait(), 1)
            await source.submit("call-1", b"silence")
            await asyncio.wait_for(source.join(), 1)
            assert delivered == [b"assistant-audio"]
            assert runtime.metrics.counter("runtime_audio_ingress_failures_total").value == 0

    asyncio.run(scenario())


def test_provider_endpoint_shortens_only_a_confirmed_silence():
    async def scenario():
        sent = asyncio.Event()
        received = []
        delivered = []

        class EndpointRecognizer:
            async def stream_transcribe(self, audio, *, sample_rate, channels):
                async for chunk in audio:
                    received.append(chunk)
                    if len(received) == 1:
                        yield TranscriptEvent("What is the weather?", True, end_of_turn=True)
                        sent.set()

        async def output(frame):
            delivered.append(frame.data)

        runtime = Runtime()
        source = AudioInput(FakeStreamingAudioProcessor())
        runtime.attach_audio_input(source)
        pipeline = build_voice_pipeline(
            EndpointRecognizer(), FakeModel(), FakeSynthesizer(), output
        )
        await runtime.register_agent(Agent(AgentConfig("agent-1", "Test")), pipeline)
        async with runtime:
            await runtime.create_session("call-1", "agent-1")
            await source.submit("call-1", b"speech")
            await asyncio.wait_for(sent.wait(), 1)
            assert not delivered
            await source.submit("call-1", b"silence")
            await asyncio.wait_for(source.join(), 1)
            assert received == [b"s" * 5120, b"q" * 10240]
            assert delivered == [b"assistant-audio"]
            assert (
                runtime.metrics.counter(
                    "runtime_turn_endpoints_total", {"reason": "stt_endpoint"}
                ).value
                == 1
            )

    asyncio.run(scenario())
