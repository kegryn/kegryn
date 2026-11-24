"""Contract tests for HTTP streaming provider adapters."""

import asyncio

import httpx
import pytest

from runtime.adapters.common import ProviderError
from runtime.adapters.openai.llm import OpenAILanguageModel
from runtime.adapters.openai.tts import OpenAISpeechSynthesizer


def test_openai_language_model_collects_streamed_response_deltas() -> None:
    async def scenario() -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            assert request.url.path == "/v1/responses"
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
        model = OpenAILanguageModel("test-key", client=client)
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
            return httpx.Response(200, content=b"\\x01\\x02\\x03\\x04")

        client = httpx.AsyncClient(
            base_url="https://api.openai.com/v1",
            transport=httpx.MockTransport(handler),
        )
        synthesizer = OpenAISpeechSynthesizer("test-key", client=client)
        frames = [
            frame
            async for frame in synthesizer.stream_synthesize(
                "Hello",
                session_id="call-1",
                sequence=7,
            )
        ]

        assert len(frames) == 1
        assert frames[0].data == b"\\x01\\x02\\x03\\x04"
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
        model = OpenAILanguageModel("test-key", client=client)
        with pytest.raises(ProviderError) as error:
            await model.generate(
                "Hello",
                session_id="call-1",
                agent_id="agent-1",
            )

        assert "test-key" not in str(error.value)
        await client.aclose()

    asyncio.run(scenario())
