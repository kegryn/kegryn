"""Contract tests for discrete and streaming provider adapters."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator

import httpx
import pytest
from runtime.context.conversation import ModelMessage, ModelToolCall
from runtime.frames.audio import AudioFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.llm import LLMGenerationProcessor
from runtime.processors.output import AudioOutputProcessor
from runtime.processors.tts import TTSProcessor
from runtime.providers.assemblyai.client import AssemblyAIConfig
from runtime.providers.assemblyai.stt import AssemblyAISpeechRecognizer
from runtime.providers.common import ProviderError
from runtime.providers.contracts import ToolDefinition
from runtime.providers.deepgram.client import DeepgramConfig
from runtime.providers.deepgram.stt import DeepgramSpeechRecognizer
from runtime.providers.events import TextDelta, ToolCallEvent
from runtime.providers.gemini import GeminiConfig, GeminiLanguageModel
from runtime.providers.openai.llm import OpenAILanguageModel
from runtime.providers.openai.stt import OpenAISpeechRecognizer
from runtime.providers.openai.tts import OpenAISpeechSynthesizer


def test_openai_language_model_collects_streamed_response_deltas() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            assert request.url.path == "/v1/responses"
            assert json.loads(request.content)["store"] is False
            assert request.headers["Authorization"] == "Bearer test-key"
            return httpx.Response(
                200,
                headers={"content-type": "text/event-stream"},
                content=(
                    b'data: {"type":"response.output_text.delta","delta":"Hello"}\n\n'
                    b'data: {"type":"response.output_text.delta","delta":" world"}\n\n'
                    b'data: {"type":"response.completed"}\n\n'
                ),
            )

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        model = OpenAILanguageModel("test-key", model="test-model", client=client)
        response = await model.generate(
            "Say hello",
            session_id="call-1",
            agent_id="agent-1",
        )

        assert response == "Hello world"
        await model.close()
        await client.aclose()

    asyncio.run(scenario())


def test_openai_speech_synthesizer_streams_pcm_frames() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            assert request.url.path == "/v1/audio/speech"
            return httpx.Response(200, content=b"\x01\x02\x03\x04")

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        synthesizer = OpenAISpeechSynthesizer("test-key", model="test-model", client=client)
        frames = [
            frame
            async for frame in synthesizer.stream_synthesize(
                "Hello",
                session_id="call-1",
                sequence=7,
            )
        ]

        assert len(frames) == 1
        assert frames[0].data == b"\x01\x02\x03\x04"
        assert frames[0].sample_rate == 24000
        assert frames[0].sequence == 7
        await synthesizer.close()
        await client.aclose()

    asyncio.run(scenario())


def test_openai_provider_errors_do_not_expose_response_bodies() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            return httpx.Response(401, content=b"secret=test-key")

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        model = OpenAILanguageModel("test-key", model="test-model", client=client)
        with pytest.raises(ProviderError) as error:
            await model.generate(
                "Hello",
                session_id="call-1",
                agent_id="agent-1",
            )

        assert "test-key" not in str(error.value)
        await client.aclose()

    asyncio.run(scenario())


class FakeStreamingModel:
    async def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> AsyncIterator[TextDelta]:
        yield TextDelta("Hello")
        yield TextDelta(" world")
        yield TextDelta("", is_final=True)


class FakeStreamingSynthesizer:
    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        assert text == "Hello world"
        for index in range(2):
            yield AudioFrame(
                session_id=session_id,
                sequence=sequence + index,
                data=bytes([index, 0]),
                sample_rate=24000,
                channels=1,
            )

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        raise AssertionError("streaming synthesizer should use stream_synthesize")


def test_pipeline_forwards_streamed_llm_text_to_streaming_tts() -> None:
    async def scenario() -> None:
        delivered: list[AudioFrame] = []
        delivered_event = asyncio.Event()

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)
            if len(delivered) == 2:
                delivered_event.set()

        pipeline = Pipeline(
            (
                LLMGenerationProcessor(FakeStreamingModel()),  # type: ignore[arg-type]
                TTSProcessor(FakeStreamingSynthesizer()),  # type: ignore[arg-type]
                AudioOutputProcessor(output),
            )
        )
        context = PipelineContext(session_id="call-2", agent_id="agent-2")
        await pipeline.process(
            TextFrame(
                session_id="call-2",
                sequence=3,
                text="Say hello",
                is_final=True,
                role="user",
            ),
            context,
        )
        await asyncio.wait_for(delivered_event.wait(), timeout=1.0)

        assert [frame.sequence for frame in delivered] == [3, 4]
        await pipeline.on_session_end("call-2")
        await pipeline.close()

    asyncio.run(scenario())


def test_openai_speech_recognizer_transcribes_a_completed_recording() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            assert request.url.path == "/v1/audio/transcriptions"
            body = request.read().decode("latin-1")
            assert "gpt-transcribe" in body
            assert 'name="audio.wav"' in body
            return httpx.Response(
                200,
                headers={"content-type": "text/event-stream"},
                content=(
                    b'data: {"type":"transcript.text.delta","delta":"Good"}\n\n'
                    b'data: {"type":"transcript.text.delta","delta":" morning"}\n\n'
                    b'data: {"type":"transcript.text.done","text":"Good morning"}\n\n'
                ),
            )

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        recognizer = OpenAISpeechRecognizer("test-key", client=client)
        transcript = await recognizer.transcribe(
            b"\x01\x00" * 160,
            sample_rate=16000,
            channels=1,
        )

        assert transcript == "Good morning"
        assert not hasattr(recognizer, "stream_transcribe")
        await recognizer.close()
        await client.aclose()

    asyncio.run(scenario())


def test_openai_adapter_emits_provider_neutral_tool_call() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            payload = json.loads(request.read())
            assert payload["tools"][0]["name"] == "lookup_weather"
            assert payload["tools"][0]["type"] == "function"
            function_arguments = json.dumps({"city": "Accra"})
            events = [
                {
                    "type": "response.output_item.added",
                    "item": {
                        "type": "function_call",
                        "id": "item-7",
                        "call_id": "call-7",
                        "name": "lookup_weather",
                        "arguments": "",
                    },
                },
                {
                    "type": "response.function_call_arguments.delta",
                    "call_id": "call-7",
                    "delta": function_arguments,
                },
                {
                    "type": "response.output_item.done",
                    "item": {
                        "type": "function_call",
                        "id": "item-7",
                        "call_id": "call-7",
                        "name": "lookup_weather",
                        "arguments": function_arguments,
                    },
                },
                {
                    "type": "response.completed",
                    "response": {"output": []},
                },
            ]
            content = "".join(f"data: {json.dumps(event)}\n\n" for event in events).encode()
            return httpx.Response(
                200,
                headers={"content-type": "text/event-stream"},
                content=content,
            )

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        model = OpenAILanguageModel("test-key", model="test-model", client=client)
        tool = ToolDefinition(
            name="lookup_weather",
            description="Look up current weather.",
            operation="weather_lookup",
            parameters={
                "type": "object",
                "properties": {"city": {"type": "string"}},
                "required": ["city"],
            },
        )
        events = [
            event
            async for event in model.stream_generate(
                "Weather in Accra?",
                session_id="call-7",
                agent_id="agent-7",
                tools=(tool,),
            )
        ]

        calls = [event for event in events if isinstance(event, ToolCallEvent)]
        assert len(calls) == 1
        assert calls[0].call_id == "call-7"
        assert calls[0].name == "lookup_weather"
        assert calls[0].arguments == {"city": "Accra"}
        await model.close()
        await client.aclose()

    asyncio.run(scenario())


def test_gemini_tool_call_and_function_result_use_neutral_history() -> None:
    async def scenario() -> None:
        request_count = 0

        def handler(request: httpx.Request) -> httpx.Response:
            nonlocal request_count
            request_count += 1
            payload = json.loads(request.read())
            if request_count == 1:
                declaration = payload["tools"][0]["functionDeclarations"][0]
                assert declaration["name"] == "lookup_weather"
                candidate = {
                    "candidates": [
                        {
                            "finishReason": "STOP",
                            "content": {
                                "role": "model",
                                "parts": [
                                    {
                                        "functionCall": {
                                            "name": "lookup_weather",
                                            "args": {"city": "Accra"},
                                            "id": "gemini-call-1",
                                        }
                                    }
                                ],
                            },
                        }
                    ]
                }
            else:
                model_parts = payload["contents"][1]["parts"]
                response_part = payload["contents"][2]["parts"][0]["functionResponse"]
                assert model_parts[0]["functionCall"]["id"] == "gemini-call-1"
                assert response_part["id"] == "gemini-call-1"
                assert response_part["name"] == "lookup_weather"
                assert response_part["response"] == {"weather": "sunny"}
                candidate = {
                    "candidates": [
                        {
                            "finishReason": "STOP",
                            "content": {
                                "role": "model",
                                "parts": [{"text": "It is sunny."}],
                            },
                        }
                    ]
                }
            candidate["usageMetadata"] = {
                "promptTokenCount": 20,
                "candidatesTokenCount": 8,
                "thoughtsTokenCount": 3,
            }
            content = f"data: {json.dumps(candidate)}\n\n".encode()
            return httpx.Response(
                200,
                headers={"content-type": "text/event-stream"},
                content=content,
            )

        client = httpx.AsyncClient(
            base_url="https://generativelanguage.googleapis.com",
            transport=httpx.MockTransport(handler),
        )
        model = GeminiLanguageModel(
            GeminiConfig(api_key="test-key", model="gemini-test"),
            client=client,
        )
        tool = ToolDefinition(
            name="lookup_weather",
            description="Look up current weather.",
            operation="weather_lookup",
            parameters={"type": "object", "properties": {"city": {"type": "string"}}},
        )
        first = [
            event
            async for event in model.stream_generate(
                "Weather in Accra?",
                session_id="call-g",
                agent_id="agent-g",
                tools=(tool,),
            )
        ]
        call = next(event for event in first if isinstance(event, ToolCallEvent))
        assert first[-1] == TextDelta.completed(20, 11)
        assert call.call_id == "gemini-call-1"
        assert call.arguments == {"city": "Accra"}

        history = (
            ModelMessage(role="user", content="Weather in Accra?"),
            ModelMessage(
                role="assistant",
                tool_calls=(
                    ModelToolCall(
                        call_id=call.call_id,
                        name=call.name,
                        arguments=call.arguments,
                    ),
                ),
            ),
            ModelMessage(
                role="tool",
                tool_call_id=call.call_id,
                name=call.name,
                content='{"weather":"sunny"}',
            ),
        )
        second = [
            event
            async for event in model.stream_generate(
                "Weather in Accra?",
                session_id="call-g",
                agent_id="agent-g",
                tools=(tool,),
                messages=history,
            )
        ]
        assert any(
            isinstance(event, TextDelta) and event.text == "It is sunny." for event in second
        )
        await model.close()
        await client.aclose()

    asyncio.run(scenario())


@pytest.mark.parametrize("provider", ["assemblyai", "deepgram"])
def test_websocket_stt_propagates_audio_source_failures(
    provider: str,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    async def scenario() -> None:
        class FakeWebSocket:
            def __init__(self) -> None:
                self.closed = asyncio.Event()

            async def __aenter__(self) -> FakeWebSocket:
                return self

            async def __aexit__(self, *_: object) -> None:
                self.closed.set()

            async def send(self, _: bytes | str) -> None:
                pass

            async def close(self) -> None:
                self.closed.set()

            def __aiter__(self) -> AsyncIterator[str]:
                async def messages() -> AsyncIterator[str]:
                    await self.closed.wait()
                    return
                    yield ""

                return messages()

        websocket = FakeWebSocket()
        if provider == "assemblyai":
            import runtime.providers.assemblyai.stt as adapter_module

            recognizer = AssemblyAISpeechRecognizer(AssemblyAIConfig(api_key="test-key"))
        else:
            import runtime.providers.deepgram.stt as adapter_module

            recognizer = DeepgramSpeechRecognizer(DeepgramConfig(api_key="test-key"))
        monkeypatch.setattr(adapter_module, "connect", lambda *_args, **_kwargs: websocket)

        async def broken_audio() -> AsyncIterator[bytes]:
            yield b"audio"
            raise RuntimeError("audio source failed")

        with pytest.raises(ProviderError, match="audio source or sender failed"):
            _ = [
                event
                async for event in recognizer.stream_transcribe(
                    broken_audio(),
                    sample_rate=16000,
                )
            ]

    asyncio.run(scenario())


def test_deepgram_requests_early_pause_hint() -> None:
    from urllib.parse import parse_qs, urlsplit

    config = DeepgramConfig(api_key="test-key")
    url = config.transcription_url(sample_rate=16000, channels=1)
    assert parse_qs(urlsplit(url).query)["endpointing"] == ["200"]


@pytest.mark.parametrize("provider", ["deepgram", "assemblyai"])
def test_live_turn_signals_are_distinct_from_transcript_finality(provider, monkeypatch):
    from runtime.providers.events import TranscriptEvent

    async def scenario():
        if provider == "deepgram":
            import runtime.providers.deepgram.stt as adapter

            recognizer = DeepgramSpeechRecognizer(DeepgramConfig(api_key="test"))
            messages = [
                {
                    "type": "Results",
                    "is_final": True,
                    "speech_final": False,
                    "channel": {"alternatives": [{"transcript": "first"}]},
                },
                {
                    "type": "Results",
                    "is_final": True,
                    "speech_final": True,
                    "channel": {"alternatives": [{"transcript": ""}]},
                },
            ]
            expected = [TranscriptEvent("first", True), TranscriptEvent("", True, True)]
        else:
            import runtime.providers.assemblyai.stt as adapter

            recognizer = AssemblyAISpeechRecognizer(AssemblyAIConfig(api_key="test"))
            messages = [
                {"type": "Turn", "transcript": "hel", "end_of_turn": False},
                {"type": "Turn", "transcript": "hello", "end_of_turn": True},
            ]
            expected = [TranscriptEvent("hel", False), TranscriptEvent("hello", True, True)]

        class Socket:
            async def __aenter__(self):
                return self

            async def __aexit__(self, *args):
                pass

            async def __aiter__(self):
                for message in messages:
                    yield json.dumps(message)

            async def send(self, data):
                pass

        async def audio():
            yield b"audio"

        monkeypatch.setattr(adapter, "connect", lambda *args, **kwargs: Socket())
        assert [
            e async for e in recognizer.stream_transcribe(audio(), sample_rate=8000)
        ] == expected

    asyncio.run(scenario())


@pytest.mark.parametrize("provider", ["cartesia", "elevenlabs"])
def test_timed_speech_tracks_only_transmitted_words(monkeypatch, provider):
    from base64 import b64encode
    from unittest.mock import AsyncMock, MagicMock

    from runtime.providers.cartesia import tts as cartesia
    from runtime.providers.elevenlabs import tts as elevenlabs

    async def scenario():
        socket = MagicMock()
        socket.send = AsyncMock()
        connection = MagicMock()
        connection.__aenter__.return_value = socket
        audio = b64encode(bytes(960)).decode()
        if provider == "cartesia":
            module = cartesia
            voice = cartesia.CartesiaSpeechSynthesizer(
                cartesia.CartesiaConfig("test"), voice_id="v"
            )
            events = [
                {"data": audio},
                {"word_timestamps": {"words": ["Hi", "all"], "end": [0.02, 0.04]}},
                {"data": audio},
                {"done": True},
            ]
        else:
            module = elevenlabs
            voice = elevenlabs.ElevenLabsSpeechSynthesizer(
                elevenlabs.ElevenLabsConfig("test"), voice_id="v"
            )
            events = [
                {
                    "audio": audio,
                    "alignment": {
                        "chars": list(part),
                        "charStartTimesMs": [0, 10, 15],
                        "charDurationsMs": [10, 10, 5],
                    },
                }
                for part in ("Hi ", "all")
            ]
            events.append({"isFinal": True})
        socket.__aiter__.return_value = [json.dumps(e) for e in events]
        connect = MagicMock(return_value=connection)
        monkeypatch.setattr(module, "connect", connect)
        delivered = []

        async def output(frame):
            delivered.append(frame)

        pipeline = Pipeline((TTSProcessor(voice), AudioOutputProcessor(output)))
        context = PipelineContext("call", "agent")
        await pipeline.process(TextFrame("call", 0, "Hi all", True, "assistant"), context)
        assert len(delivered) == 2
        if provider == "cartesia":
            assert "test" not in connect.call_args.args[0]
            assert connect.call_args.kwargs["additional_headers"]["X-API-Key"] == "test"
            assert "test" not in repr(cartesia.CartesiaConfig("test"))
        assert context.speech.spoken(159) == ""
        assert context.speech.spoken(160) == "Hi"
        assert context.speech.spoken(320) == "Hi all"

    asyncio.run(scenario())


def test_alignment_rejects_invented_words_and_invalid_times():
    from runtime.providers.events import WordAlignment

    for words, ends in [(["other"], [1]), (["Hi"], [float("nan")]), (["Hi", "all"], [1, 0.5])]:
        assert WordAlignment("Hi all", 24000).update(words, ends) == ()


def test_sse_handles_multiline_and_unterminated_events():
    from runtime.providers.common import iter_sse

    async def scenario():
        response = httpx.Response(
            200, text='data: {"value":\ndata: 1}\n\ndata: [DONE]\n\ndata: {"value": 2}'
        )
        assert [event async for event in iter_sse(response)] == [{"value": 1}, {"value": 2}]
        for ending in ("", "\n\n"):
            with pytest.raises(ProviderError, match="malformed SSE JSON"):
                await anext(iter_sse(httpx.Response(200, text="data: invalid" + ending)))

    asyncio.run(scenario())
