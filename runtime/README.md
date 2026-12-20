# Kegryn Runtime

Kegryn’s Python runtime handles live voice calls. Go admits each call and
authorizes tools. Python processes the audio and streams the response back
to RTPengine.

**Audio → Silero VAD → STT → Presidio → LLM → optional tools → TTS → Audio**

Each call has a bounded asyncio queue. When the caller speaks over a
response, the runtime cancels generation and clears queued playback.

## Providers

| Role | Supported providers |
| --- | --- |
| Streaming STT | AssemblyAI, Deepgram |
| LLM | Gemini, OpenAI |
| TTS | Deepgram, OpenAI |

Customers select one provider and model per stage and supply their own keys.
[Agent composition](agents/composer.py) requires all three selections. The
[registry](registry.py) lists supported adapters. There is no automatic provider
selection or fallback. Each worker accepts up to 32 concurrent calls by default.
[The voice pipeline](pipeline/pipeline.py) connects the stages.

## Turn telemetry

The monitoring overlay exports traces to Alloy and exposes Prometheus metrics on
the private telemetry network. The Grafana overview shows turn latency, queue
waits, interruptions, provider usage and playback underruns. First audio means
the first non-silent RTP packet sent locally. Speech-end latency includes the
trailing silence measured by VAD. Endpoint latency excludes that silence.

To enable cost estimates, mount a read-only JSON file at
`/etc/kegryn/provider-rates.json` on each runtime worker. Use `provider/model`
keys and USD per individual unit. This example uses illustrative rates.

```json
{
  "openai/example-model": {"input_tokens": 0.000001, "output_tokens": 0.000002},
  "deepgram/example-stt": {"audio_seconds": 0.0001},
  "deepgram/example-tts": {"characters": 0.00001}
}
```

Usage counts audio consumed by STT, submitted synthesis characters including
retries, and token counts returned by OpenAI or Gemini. Missing rates leave
usage marked `priced="no"`. Missing token reports increment
`runtime_provider_missing_usage_total`. Estimates exclude unreported usage
and do not affect customer credits or settlement.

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

See the [runtime service configuration](../deploy/compose/compose.yaml) for model and provider file mounts.
