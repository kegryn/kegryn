# Kegryn Runtime

Kegryn’s Python runtime handles live voice calls. Go admits each call and
authorizes tools. Python processes the audio and streams the response back
to RTPengine.

**Audio → Silero VAD → STT → Presidio → LLM → optional tools → TTS → Audio**

Each call has a bounded asyncio queue. When the caller speaks over a
response, the runtime cancels generation and clears queued playback.

## Providers

| Role | Default providers |
| --- | --- |
| Streaming STT | AssemblyAI, Deepgram |
| LLM | Gemini, OpenAI |
| TTS | Deepgram, OpenAI |

[Agent configuration](agent.py) selects a provider and model for each stage.
[The voice pipeline](pipeline/voice.py) connects the stages.

## Development

Run from the repository root with Python 3.12 and [uv](https://docs.astral.sh/uv/).

```sh
uv sync --locked --project runtime --group dev
uv run --locked --project runtime python -m grpc_tools.protoc \
  -I proto --python_out=. --grpc_python_out=. proto/kegryn/runtime/runtime.proto
uv run --locked --project runtime python -m pytest -q runtime/tests
uv run --locked --project runtime ruff check runtime
uv run --locked --project runtime ruff format --check runtime
```

## Further reading

- [Voice deployment](../deploy/compose/README.md#voice-deployment) covers the model, credentials, routing, and concurrency settings.
- [Local verification](COMPLETION.md#local-verification) covers SIP integration and audio latency benchmarks.
- [Acceptance criteria](COMPLETION.md) track production readiness.
