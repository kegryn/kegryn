# Kegryn Runtime

Kegryn’s Python runtime handles live voice calls. Go admits each call and
authorizes tools. Python processes the audio and streams the response back
to RTPengine.

**Audio → Silero VAD → STT → Presidio → LLM → optional tools → TTS → Audio**

Go sets the privacy policy at admission. All calls mask credentials. Starter,
Growth and Enterprise calls also redact PII in transcripts, responses and tool
payloads. Developer calls may send personal information to downstream providers.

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

## Customer recording storage

Recording is off by default. After obtaining the necessary consent, an organization
with BYOS can enable it on its active S3-compatible integration. The setting applies
to newly admitted runtime calls. Send `false` to disable capture for future calls.

```http
PUT /v1/storage/{storage_integration_id}/recording
Content-Type: application/json

{"record_calls": true}
```

The Go server pins the destination during admission. The leased private RTPengine
leg captures 8 kHz PCM16 stereo WAV with caller audio on the left and transmitted
agent audio on the right. Calls bypassing the runtime are outside this capture path.
Recordings contain original audio, including speech that transcript privacy checks
may redact. Use encrypted host storage for the shared staging volume. Only the
runtime and upload worker mount it. Allow about 115 MB per recorded call-hour,
plus space for uploads awaiting retry.

The worker processes finalized files only. S3 must honor conditional PUT with
`If-None-Match: *`. A retry verifies the existing audio before marking an upload
complete. The worker removes staged files after completion or terminal failure.
An interrupted partial file is discarded after terminal reconciliation. Monitor
`runtime_recording_failures_total` and recording failure events. Configure a
recording retention policy and bucket lifecycle rules for noncurrent versions.

## Turn telemetry

Set OTEL_EXPORTER_OTLP_TRACES_ENDPOINT to export traces. The overlay scrapes metrics on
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
