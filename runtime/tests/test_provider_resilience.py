"""Same-provider recovery and resource ownership."""

import asyncio
import json
from contextlib import aclosing

import httpx
import pytest
from runtime.execution import deadlines
from runtime.execution.deadlines import Circuit, CircuitOpen, bounded_stream
from runtime.pipeline.pipeline import Pipeline
from runtime.providers.common import ProviderDisconnected, ProviderRejected, RateLimited
from runtime.providers.deepgram import tts
from runtime.providers.openai.llm import OpenAILanguageModel


def test_exclusive_recovery_probe(monkeypatch):
    clock = 1
    monkeypatch.setattr(deadlines, "monotonic", lambda: clock)
    breaker = Circuit()
    for _ in range(3):
        with pytest.raises(ProviderDisconnected), breaker.attempt():
            raise ProviderDisconnected()
    with pytest.raises(CircuitOpen), breaker.attempt():
        pytest.fail("circuit admitted request")
    clock += 16
    with breaker.attempt():
        with pytest.raises(CircuitOpen), breaker.attempt():
            pytest.fail("duplicate probe")
    assert breaker.failures == 0
    with pytest.raises(RateLimited), breaker.attempt():
        raise RateLimited()
    with pytest.raises(CircuitOpen), breaker.attempt():
        pytest.fail("rate limit ignored")


@pytest.mark.parametrize(
    ("status", "failure"),
    [(401, ProviderRejected), (400, ProviderRejected), (429, RateLimited), (503, None)],
)
def test_http_recovery_uses_one_endpoint(status, failure):
    async def scenario():
        attempts = []

        def serve(request):
            attempts.append(request.url)
            if len(attempts) == 1:
                return httpx.Response(status, content=b"private error details")
            return httpx.Response(200, content=b'data: {"type":"response.completed"}\n\n')

        async with httpx.AsyncClient(
            base_url="https://api.openai.com/v1", transport=httpx.MockTransport(serve)
        ) as client:
            model = OpenAILanguageModel("key", model="test", client=client)

            def generate():
                return model.stream_generate("hello", session_id="one", agent_id="agent")

            stream = bounded_stream(generate, retry_first=True)
            if failure:
                with pytest.raises(failure) as caught:
                    await anext(stream)
                assert "private" not in str(caught.value)
                assert len(attempts) == 1
            else:
                assert [event.is_final async for event in stream] == [True]
                assert len(attempts) == 2 and attempts[0] == attempts[1]

    asyncio.run(scenario())


def test_no_retry_after_output_or_for_nonreplayable_operations():
    async def scenario():
        calls = 0

        async def provider():
            nonlocal calls
            calls += 1
            if calls == 1:
                yield "partial"
            raise ProviderDisconnected()

        stream = bounded_stream(provider, retry_first=True)
        assert await anext(stream) == "partial"
        with pytest.raises(ProviderDisconnected):
            await anext(stream)
        assert calls == 1
        with pytest.raises(ProviderDisconnected):
            await anext(bounded_stream(provider))
        assert calls == 2

    asyncio.run(scenario())


def test_deepgram_reuses_only_flushed_socket(monkeypatch):
    sockets = []

    class Socket:
        close_code = None

        async def send(self, message):
            if json.loads(message)["type"] == "Speak":
                self.messages = iter([b"pcm!", '{"type":"Flushed"}'])

        def __aiter__(self):
            return self

        async def __anext__(self):
            return next(self.messages)

        async def close(self):
            self.close_code = 1000

    async def connect(*args, **kwargs):
        sockets.append(Socket())
        return sockets[-1]

    async def scenario():
        voice = tts.DeepgramSpeechSynthesizer(tts.DeepgramConfig("key"))
        await voice.prewarm()
        for index in range(2):
            await voice.synthesize("sentence", session_id="a", sequence=index)
        assert len(sockets) == 1
        async with aclosing(
            voice.stream_synthesize("interrupted", session_id="a", sequence=2)
        ) as stream:
            assert (await anext(stream)).data == b"pcm!"
        assert sockets[0].close_code == 1000
        await voice.synthesize("new", session_id="a", sequence=3)
        await voice.synthesize("other", session_id="b", sequence=4)
        await voice.close()
        assert len(sockets) == 3 and all(socket.close_code for socket in sockets)

    monkeypatch.setattr(tts, "connect", connect)
    asyncio.run(scenario())


def test_pipeline_joins_unfinished_warmup():
    async def scenario():
        started = asyncio.Event()
        stopped = asyncio.Event()

        class Slow:
            async def prewarm(self):
                started.set()
                try:
                    await asyncio.Future()
                finally:
                    stopped.set()

        pipeline = Pipeline(())
        pipeline.prewarm(Slow(), Circuit())
        async with asyncio.timeout(1):
            await started.wait()
            await pipeline.close()
        assert stopped.is_set()

    asyncio.run(scenario())


def test_provider_socket_refuses_redirects_with_custom_credentials():
    from runtime.providers.common import ProviderSocket
    from websockets.datastructures import Headers
    from websockets.exceptions import InvalidStatus
    from websockets.http11 import Response

    headers = Headers({"Location": "wss://other.example/ws"})
    redirect = InvalidStatus(Response(307, "Temporary Redirect", headers))
    socket = ProviderSocket("wss://speech.example/ws", additional_headers={"xi-api-key": "test"})
    assert socket.process_redirect(redirect) is redirect


def test_assemblyai_closes_failed_greetings_and_partial_streams(monkeypatch):
    from unittest.mock import AsyncMock, MagicMock

    from runtime.providers.assemblyai import tts as assembly
    from runtime.providers.common import ProviderError

    async def scenario():
        voice = assembly.AssemblyAISpeechSynthesizer("test")
        for greeting in ("invalid", '{"type":"Begin"}'):
            socket = MagicMock(close_code=None)
            socket.recv = AsyncMock(return_value=greeting)
            socket.send = AsyncMock()
            socket.close = AsyncMock()
            socket.__aiter__.return_value = ['{"type":"Audio","audio":"AQI="}']
            monkeypatch.setattr(assembly, "connect", AsyncMock(return_value=socket))
            async with aclosing(
                voice.stream_synthesize("test", session_id="a", sequence=1)
            ) as stream:
                if greeting == "invalid":
                    with pytest.raises(ProviderError):
                        await anext(stream)
                else:
                    assert (await anext(stream)).data == bytes([1, 2])
            socket.close.assert_awaited_once()
        await voice.close()

    asyncio.run(scenario())
