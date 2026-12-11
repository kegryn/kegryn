# Kegryn Runtime

The runtime is Kegryn's Python execution layer for voice sessions. It has one
execution model: a Kegryn-owned, composable **STT → privacy → LLM → authorized
tools → TTS** pipeline.

There is no Realtime speech-to-speech (S2S) mode, provider-owned conversation
loop, or S2S fallback. Streaming STT and streaming TTS are supported as
individual provider operations; neither changes the execution model.

## Runtime status

The repository contains the core runtime, audio processing, session and worker
lifecycle, provider adapters, and canonical voice-pipeline components. The
service is not yet a complete call-execution deployment.

In particular, production provider composition, RTPengine media-bridge
integration, and session lifecycle RPC wiring are not complete. Until those
components are configured, the gRPC health service reports `NOT_SERVING` and
runtime status reports both runtime and media bridge as unconfigured. Do not
treat a running gRPC process as a ready voice runtime.

See [Runtime Completion](COMPLETION.md) for the acceptance criteria and
remaining implementation work.

## Execution model

```text
Audio Input
  → AudioIngress
      → decode / normalize / resample / VAD / turn coordination
  → RuntimeSession / Worker
  → Streaming STT
  → Transcript Privacy (when required by policy)
  → Streaming LLM
  → Authorized Tool Execution (when configured)
  → Streaming TTS
  → Audio Output
```

Kegryn owns sequencing, interruption, session state, provider orchestration,
tool authorization, and output delivery. Provider adapters implement discrete
STT, LLM, and TTS contracts; they do not own the call loop.

The OpenAI transcription adapter currently accepts a completed recording.
Its HTTP response can stream transcript events, but the audio upload itself is
buffered. It therefore implements the buffered recognizer contract and is not
accepted by the canonical streaming voice-pipeline builder. Use a provider
adapter implementing `StreamingSpeechRecognizer` for live audio ingress.

## Audio and inference dependencies

| Dependency | Runtime responsibility |
| --- | --- |
| `asyncio` | Tasks, queues, cancellation, synchronization, and asynchronous I/O |
| `uvloop` | Optional high-performance asyncio event loop on supported POSIX systems |
| `PyAV` | Audio container and codec decoding |
| `NumPy` | PCM sample arrays and audio transformations |
| `soxr` | Stateful, streaming sample-rate conversion |
| `Silero VAD` | Voice activity detection |
| `ONNX Runtime` | Local Silero model inference |
| `Presidio` | Transcript PII analysis and anonymization |

The Silero ONNX model is provisioned by the deployment. Runtime startup does
not download model artifacts.

## Package map

| Package | Responsibility |
| --- | --- |
| `adapters/` | Discrete provider integrations for STT, LLM, and TTS |
| `agents/` | Agent identity, configuration, and lifecycle |
| `audio/` | Audio formats, decoding, resampling, VAD, ingress, and output |
| `bridge/` | Runtime/control-plane authorization and transport contracts |
| `frames/` | Typed audio, control, text, and tool frames |
| `pipeline/` | Ordered processing pipeline and canonical voice composition |
| `privacy/` | Transcript PII analysis and anonymization |
| `processors/` | Speech, language, and authorized tool execution stages |
| `session/` | Per-call state, sequencing, and lifecycle |
| `telemetry/` | Metrics and tracing |
| `turns/` | Speech-turn detection and coordination |
| `worker/` | Per-session work scheduling and execution |
| `tests/` | Unit, integration, provider-contract, and opt-in acceptance tests |

## Security and lifecycle invariants

- Audio ingress is the sole owner of decoding, normalization, resampling, and
  VAD for the canonical path.
- Privacy processing runs after STT and before LLM when required by the
  configured security policy. A privacy-processing failure withholds the
  original transcript.
- Every tool invocation must be authorized against current call/session state
  and use a task-scoped, single-use ephemeral token.
- Session sequencing, turn coordination, interruption, worker lifecycle,
  cancellation, and audio output remain runtime responsibilities.
- Provider-specific SDK types stay inside adapter packages.
- Application code uses asyncio APIs. Event-loop selection belongs to the
  service entrypoint, where uvloop may be selected on supported platforms.

## Development

Build the runtime container from the repository root:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

If your build uses an HTTPS proxy with a custom CA, add
`--secret id=ca_bundle,src=/path/to/combined-ca-bundle.pem` to the Docker command.

Generate the gRPC bindings and run the runtime tests from the repository root:

```sh
uv run --locked --project runtime python -m grpc_tools.protoc \
  -I proto \
  --python_out=. \
  --grpc_python_out=. \
  proto/kegryn/runtime/runtime.proto
uv run --locked --project runtime python -m pytest runtime/tests
```

Run lint and formatting checks from the repository root:

```sh
uv run --locked --project runtime ruff check runtime
uv run --locked --project runtime ruff format --check runtime
```

## Documentation

- [Runtime Completion](COMPLETION.md) — structural, functional, and
  operational acceptance criteria.
