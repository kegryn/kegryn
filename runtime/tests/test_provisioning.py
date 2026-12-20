"""Provisioning probes never make live, billable provider requests."""

import asyncio
from types import SimpleNamespace
from unittest.mock import AsyncMock, Mock

import httpx
import pytest
from kegryn.runtime import runtime_pb2 as pb
from runtime.bridge.service import RuntimeService
from runtime.providers import Provider, verification
from runtime.providers.assemblyai import verification as assemblyai
from runtime.providers.deepgram import verification as deepgram
from runtime.providers.gemini import verification as gemini
from runtime.providers.openai import verification as openai
from runtime.registry import SUPPORTED_PROVIDERS


def test_catalog_is_metadata_only() -> None:
    check = AsyncMock()
    providers = {
        "local": Provider(stt=Mock()),
        "key-only": Provider(llm=Mock(), verify=check, validates_models=False),
    }
    service = RuntimeService(composer=SimpleNamespace(providers=providers))
    context = Mock()

    async def run() -> None:
        response = await service.ListProviders(pb.ListProvidersRequest(), context)
        assert [item.name for item in response.providers] == ["key-only", "local"]
        assert not response.providers[1].credential_verification
        assert not response.providers[0].model_validation
        for name in providers:
            result = await service.ValidateModel(
                pb.ValidateModelRequest(
                    provider=name,
                    credential="secret",
                    models=[pb.ModelSelection(role="llm", model="x")],
                ),
                context,
            )
            assert result.result == pb.VerificationResponse.RESULT_UNSUPPORTED
        check.assert_not_awaited()

    asyncio.run(run())


def test_openai_shared_credential(monkeypatch: pytest.MonkeyPatch) -> None:
    catalog = AsyncMock(
        return_value={"data": [{"id": "gpt-4o"}, {"id": "tts-1"}, {"id": "gpt-realtime"}]}
    )
    monkeypatch.setattr(openai, "get", catalog)
    asyncio.run(openai.verify("key", (("llm", "gpt-4o"), ("tts", "tts-1"))))
    catalog.assert_awaited_once_with(
        "https://api.openai.com/v1/models", {"Authorization": "Bearer key"}
    )
    for stage in (("tts", "gpt-4o"), ("llm", "gpt-realtime"), ("llm", "gpt-missing")):
        with pytest.raises(verification.ModelUnavailable):
            asyncio.run(openai.verify("key", (stage,)))


def test_deepgram_project_streaming_access(monkeypatch: pytest.MonkeyPatch) -> None:
    project = {"projects": [{"project_id": "0163ffce-d11a-4684-981b-192cb270d522"}]}
    catalog = {
        "stt": [{"name": "nova", "streaming": True}, {"name": "batch"}],
        "tts": [{"canonical_name": "aura"}],
    }
    get = AsyncMock(side_effect=[project, catalog, project, catalog])
    monkeypatch.setattr(deepgram, "get", get)
    asyncio.run(deepgram.verify("key", (("stt", "nova"), ("tts", "aura"))))
    with pytest.raises(verification.ModelUnavailable):
        asyncio.run(deepgram.verify("key", (("stt", "batch"),)))


def test_gemini_generation_required(monkeypatch: pytest.MonkeyPatch) -> None:
    get = AsyncMock(
        return_value={"name": "models/example", "supportedGenerationMethods": ["embedContent"]}
    )
    monkeypatch.setattr(gemini, "get", get)
    with pytest.raises(verification.ModelUnavailable):
        asyncio.run(gemini.verify("key", (("llm", "example"),)))


def test_stream_ends_without_audio(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(assemblyai, "get", AsyncMock(return_value={"token": "temporary"}))
    stream = AsyncMock()
    stream.recv.return_value = '{"type":"Begin","id":"test"}'
    manager = AsyncMock()
    manager.__aenter__.return_value = stream
    monkeypatch.setattr(assemblyai, "StreamingProbe", Mock(return_value=manager))
    asyncio.run(assemblyai.verify("key", (("stt", "example"),)))
    stream.send.assert_awaited_once_with('{"type":"Terminate"}')


@pytest.mark.parametrize("status", [302, 401, 403, 429, 503])
def test_http_failures(monkeypatch: pytest.MonkeyPatch, status: int) -> None:
    calls = []

    def respond(request: httpx.Request) -> httpx.Response:
        calls.append(request.url.host)
        return httpx.Response(status, headers={"location": "https://other.invalid/"})

    client = httpx.AsyncClient
    monkeypatch.setattr(
        httpx, "AsyncClient", lambda **kw: client(transport=httpx.MockTransport(respond), **kw)
    )
    error = verification.CredentialRejected if status in (401, 403) else httpx.HTTPStatusError
    with pytest.raises(error):
        asyncio.run(SUPPORTED_PROVIDERS["openai"].verify("key", ()))
    assert calls == ["api.openai.com"]


@pytest.mark.parametrize(
    "name,model,header",
    [
        ("cartesia", "sonic-3", "X-API-Key"),
        ("elevenlabs", "eleven_flash_v2_5", "xi-api-key"),
    ],
)
def test_customer_voice_isolation(monkeypatch, name, model, header):
    provider = SUPPORTED_PROVIDERS[name]
    assert provider.roles == ("tts",)
    assert provider.validates_models
    calls = []

    async def respond(request):
        await asyncio.sleep(0)
        assert request.url.host == f"api.{name}." + ("ai" if name == "cartesia" else "io")
        key = request.headers[header]
        calls.append(key)
        if request.url.path == "/v1/models":
            return httpx.Response(200, json=[{"model_id": model, "can_do_text_to_speech": True}])
        voice = request.url.path.split("/")[-1]
        if voice != key + "Voice":
            return httpx.Response(404)
        return httpx.Response(200, json={"id": voice, "voice_id": voice})

    client = httpx.AsyncClient
    monkeypatch.setattr(
        httpx, "AsyncClient", lambda **kw: client(transport=httpx.MockTransport(respond), **kw)
    )

    async def customer(key):
        value = f"{model}:{key}Voice"
        await provider.verify(key, (("tts", value),))
        adapter = provider.tts(key, value)
        assert adapter._config.api_key == key
        assert adapter._config.model_id == model
        assert adapter._voice_id == key + "Voice"
        assert key not in repr(adapter._config)

    async def scenario():
        await asyncio.gather(customer("tenantA"), customer("tenantB"))
        assert set(calls) == {"tenantA", "tenantB"}
        for value in (f"{model}:tenantBVoice", "unknown:tenantAVoice", f"{model}:../other", model):
            with pytest.raises(verification.ModelUnavailable):
                await provider.verify("tenantA", (("tts", value),))

    asyncio.run(scenario())
