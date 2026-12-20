"""Tests for the composed downstream voice pipeline."""

import asyncio
from collections.abc import AsyncIterator

from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import build_voice_pipeline
from runtime.providers.events import TranscriptEvent
from runtime.sessions.session import RuntimeSession


class FakeRecognizer:
    def __init__(self) -> None:
        self.first_chunk_received = asyncio.Event()
        self.stream_finished = asyncio.Event()

    async def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        assert sample_rate == 16000
        assert channels == 1
        received: list[bytes] = []
        async for chunk in audio:
            received.append(chunk)
            self.first_chunk_received.set()
        assert b"".join(received) == b"microphone"
        self.stream_finished.set()
        yield TranscriptEvent("What is", is_final=True)
        yield TranscriptEvent("a partial guess", is_final=False)
        yield TranscriptEvent("the weather?", is_final=True)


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


def build_test_pipeline(output):
    return build_voice_pipeline(
        FakeRecognizer(),
        FakeModel(),
        FakeSynthesizer(),
        output,
    )


def test_voice_pipeline_connects_normalized_audio_stt_llm_tts_and_output() -> None:
    async def scenario() -> None:
        delivered: list[AudioFrame] = []
        delivered_event = asyncio.Event()

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)
            delivered_event.set()

        recognizer = FakeRecognizer()
        pipeline = build_voice_pipeline(
            recognizer,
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
        await asyncio.wait_for(recognizer.first_chunk_received.wait(), timeout=1.0)

        # STT has received audio while the user is still speaking. LLM execution
        # remains gated on the ordered turn-end control.
        assert not recognizer.stream_finished.is_set()

        turn_end = ControlFrame(
            session_id="call-1",
            sequence=2,
            action="user_turn_ended",
        )
        await pipeline.process(turn_end, context)
        await asyncio.wait_for(recognizer.stream_finished.wait(), timeout=1.0)
        await asyncio.wait_for(delivered_event.wait(), timeout=1.0)

        assert len(delivered) == 1
        assert delivered[0].data == b"assistant-audio"
        await pipeline.on_session_end("call-1")
        await pipeline.close()

    asyncio.run(scenario())


def test_pipeline_rejects_frames_from_another_session() -> None:
    async def scenario() -> None:
        async def discard_output(frame: AudioFrame) -> None:
            return None

        pipeline = build_test_pipeline(discard_output)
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


class BlockingModel:
    def __init__(self) -> None:
        self.started = asyncio.Event()
        self.cancelled = asyncio.Event()

    async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
        self.started.set()
        try:
            await asyncio.Event().wait()
        except asyncio.CancelledError:
            self.cancelled.set()
            raise


def test_new_user_turn_cancels_in_flight_llm_generation() -> None:
    async def scenario() -> None:
        model = BlockingModel()

        async def output(frame: AudioFrame) -> None:
            return None

        pipeline = build_voice_pipeline(
            FakeRecognizer(),
            model,
            FakeSynthesizer(),
            output,
        )
        session = RuntimeSession("call-2", "agent-1", pipeline)
        session.start()

        user_text = TextFrame(
            session_id="call-2",
            sequence=1,
            text="Tell me something",
            is_final=True,
            role="user",
        )
        generation = asyncio.create_task(session.process(user_text))
        await asyncio.wait_for(model.started.wait(), timeout=1.0)

        interruption = ControlFrame(
            session_id="call-2",
            sequence=2,
            action="user_turn_started",
        )
        await asyncio.wait_for(session.process(interruption), timeout=1.0)
        await asyncio.wait_for(model.cancelled.wait(), timeout=1.0)

        result = await asyncio.gather(generation, return_exceptions=True)
        assert isinstance(result[0], asyncio.CancelledError)

        await session.close()

    asyncio.run(scenario())


def test_composer_validates_roles_before_resolving_credentials() -> None:
    from itertools import product
    from unittest.mock import AsyncMock

    import pytest

    pb = pytest.importorskip("kegryn.runtime.runtime_pb2")
    from runtime.agents.composer import AgentComposer

    async def scenario() -> None:
        resolve = AsyncMock(return_value="test-key")
        composer = AgentComposer(resolve, AsyncMock(), AsyncMock())
        config = pb.AgentConfiguration(instructions="Answer briefly")
        for ref in (config.stt, config.llm, config.tts):
            ref.model = "test-model"
            ref.credential_ref = "credential"
        config.stt.provider = "deepgram"
        config.llm.provider = "openai"
        for provider in ("", "unknown", "assemblyai"):
            config.tts.provider = provider
            with pytest.raises(ValueError, match="unsupported"):
                await composer.compose("org", "agent", config)
        resolve.assert_not_awaited()

        for stt, llm, tts in product(
            ("deepgram", "assemblyai"),
            ("openai", "gemini"),
            ("openai", "deepgram", "cartesia", "elevenlabs"),
        ):
            config.stt.provider, config.llm.provider, config.tts.provider = stt, llm, tts
            config.tts.model = {
                "cartesia": "sonic-3:voice",
                "elevenlabs": "eleven_flash_v2_5:voice",
            }.get(tts, "test-model")
            agent, pipeline = await composer.compose("org", "agent", config)
            try:
                assert agent.agent_id == "agent"
                assert [call.args for call in resolve.await_args_list] == [
                    ("org", provider, "credential") for provider in (stt, llm, tts)
                ]
            finally:
                resolve.reset_mock()
                await pipeline.close()

    asyncio.run(scenario())


def test_provider_registry_rolls_back_partial_composition() -> None:
    from unittest.mock import AsyncMock, Mock

    import pytest

    pb = pytest.importorskip("kegryn.runtime.runtime_pb2")
    from runtime.agents.composer import AgentComposer
    from runtime.providers import Provider

    async def scenario() -> None:
        recognizer = AsyncMock()
        model = AsyncMock()
        stt = Mock(return_value=recognizer)
        llm = Mock(return_value=model)
        tts = Mock(side_effect=ValueError("invalid voice"))
        registry = {"a": Provider(stt=stt), "b": Provider(llm=llm), "c": Provider(tts=tts)}
        resolver = AsyncMock(side_effect=["stt-key", "llm-key", "tts-key"])
        composer = AgentComposer(resolver, AsyncMock(), AsyncMock(), providers=registry)
        config = pb.AgentConfiguration(instructions="Keep it short")
        for ref, provider in zip(
            (config.stt, config.llm, config.tts), ("a", "b", "c"), strict=True
        ):
            ref.provider = provider
            ref.model = f"{provider}-model"
            ref.credential_ref = f"{provider}-credential"
        with pytest.raises(ValueError, match="invalid voice"):
            await composer.compose("org", "agent", config)
        stt.assert_called_once_with("stt-key", "a-model")
        llm.assert_called_once_with("llm-key", "b-model", "Keep it short")
        tts.assert_called_once_with("tts-key", "c-model")
        recognizer.close.assert_awaited_once()
        model.close.assert_awaited_once()

    asyncio.run(scenario())


def test_managed_keys_never_fall_back_to_worker_files() -> None:
    from unittest.mock import AsyncMock

    import pytest

    pb = pytest.importorskip("kegryn.runtime.runtime_pb2")
    from runtime.agents.composer import AgentComposer

    async def scenario() -> None:
        resolver = AsyncMock()
        composer = AgentComposer(resolver, AsyncMock(), AsyncMock())
        config = pb.AgentConfiguration(instructions="Test")
        config.stt.provider = "deepgram"
        config.llm.provider = config.tts.provider = "openai"
        for ref in (config.stt, config.llm, config.tts):
            ref.model = "test"
            ref.credential = "customer-key"
        for missing in ("", "   "):
            config.llm.credential = missing
            with pytest.raises(ValueError, match="credential unavailable"):
                await composer.compose("org", "agent", config)
        resolver.assert_not_awaited()

    asyncio.run(scenario())


def test_concurrent_organization_credentials(monkeypatch) -> None:
    from types import SimpleNamespace
    from unittest.mock import Mock

    import pytest

    pb = pytest.importorskip("kegryn.runtime.runtime_pb2")
    from runtime.agents import composer
    from runtime.providers import Provider

    async def resolve(org, provider, ref):
        await asyncio.sleep(0)
        assert ref == "same-ref"
        return f"{org}-{provider}"

    def build(stt, llm, tts, output, *, circuits, **kwargs):
        return SimpleNamespace(keys=(stt, llm, tts), circuits=circuits)

    monkeypatch.setattr(composer, "build_voice_pipeline", build)
    registry = {
        "speech": Provider(stt=lambda key, model: key, tts=lambda key, model: key),
        "language": Provider(llm=lambda key, model, instructions: key),
    }
    worker = composer.AgentComposer(resolve, Mock(), Mock(), providers=registry)
    config = pb.AgentConfiguration(instructions="Answer briefly")
    for ref, provider in zip(
        (config.stt, config.llm, config.tts), ("speech", "language", "speech"), strict=True
    ):
        ref.provider = provider
        ref.model = "selected"
        ref.credential_ref = "same-ref"

    async def scenario():
        (_, first), (_, second) = await asyncio.gather(
            worker.compose("one", "agent", config), worker.compose("two", "agent", config)
        )
        assert first.keys == ("one-speech", "one-language", "one-speech")
        assert second.keys == ("two-speech", "two-language", "two-speech")
        assert all(a is not b for a, b in zip(first.circuits, second.circuits, strict=True))

    asyncio.run(scenario())
