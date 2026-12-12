# Kegryn Runtime

The runtime is Kegryn's Python execution layer for voice sessions. It has one
execution model: a Kegryn-owned, composable **STT → privacy → LLM → authorized
tools → TTS** pipeline.

There is no Realtime speech-to-speech (S2S) mode, provider-owned conversation
loop, or S2S fallback. Streaming STT and streaming TTS are supported as
individual provider operations; neither changes the execution model.

## Runtime status

The repository contains the core runtime, audio processing, session
lifecycle, provider adapters, and canonical voice-pipeline components. The
service is not yet a complete call-execution deployment.

The optional [voice overlay](../deploy/compose/voice.yaml) loads Silero VAD
and the credential resolver. Supply absolute paths in `SILERO_VAD_FILE` and
`RUNTIME_PROVIDERS_FILE` readable by UID 10001. The mounted JSON maps
organization UUID → provider → credential reference → key. Keep this file
outside the checkout. Set `RTPENGINE_ADVERTISED_IP` to the public media IP.
Use `RUNTIME_ENDPOINTS` for a comma-separated list of individually addressable
worker names on port 8090. Each must resolve on the private control and voice
media networks. A new worker boot has its own ID. Sessions stay on their
original boot and expire if it stops renewing. Set `RUNTIME_MAX_SESSIONS`
on each worker to limit admission. The default is 128, pending load testing.

### Why voice-signaling runs separately

The [voice-signaling command](../server/cmd/voice-signaling/main.go) starts
a SIP endpoint on UDP 127.0.0.1:5070 in the OpenSIPS network namespace.
Running it there lets OpenSIPS forward authenticated INVITEs without
publishing another SIP port. The main Go server runs in a different
network namespace and owns admission, authorization and persistence.

The adapter sends the offer and dialog events to Go over mTLS. It returns
the Python worker’s media address in the SDP answer. RTPengine exchanges
audio directly with Python. The adapter never handles audio packets.

### Routing an inbound call

Configure an active inbound trunk with PCMU and a voice-enabled E.164 number.
Insert an approved row into `inbound_voice_versions` with that phone number
ID, organization ID and immutable agent version ID. Apply migration 029
before enabling the route. No number receives an automatic default version.

OpenSIPS anchors the authenticated trunk offer through RTPengine. The
adapter uses the dedicated `runtime_media_tls` identity on `server:8091`.
Go checks DID ownership and trunk limits before accepting the offer.
An ACK activates the persisted call. BYE ends it. A lost signaling heartbeat
expires after 20 seconds and a lost runtime lease after 30 seconds.
The private leg uses 20 ms mono 8 kHz PCMU. The only built-in tool is
`call_status` with operation `read` and empty arguments. PostgreSQL checks
the binding and call state on the authorization and execution paths.

The Compose health probe measures transport availability. Voice status
remains unconfigured until a worker has composed an agent. Validate the
actual OpenSIPS and RTPengine deployment with a test carrier before routing
customer traffic.

### Local integration test

Generate both protobuf bindings and install the runtime dev dependencies.
From `server/`, set `VOICE_TEST_POSTGRES` to a disposable PostgreSQL DSN and
run `go test ./cmd/runtime-pki -run TestVoiceControl -count=1 -v`. This test
uses a transaction-scoped schema, managed test certificates, a Python
subprocess, SIP loopback on port 5070, and UDP media on port 30081.
It emulates the rewritten RTPengine offer and sends an INVITE, ACK and BYE. Set `SILERO_VAD_MODEL` to an
absolute Silero ONNX path and `VOICE_TEST_PCMU` to a short raw 8 kHz mono
µ-law speech file to exercise Silero and soxr. Otherwise VAD is simulated.
STT, language generation and synthesis are deterministic fixtures. The
test uses real Presidio and a single-use call-status tool.

See [Runtime Completion](COMPLETION.md) for the acceptance criteria and
remaining implementation work.

## Execution model

```text
Audio Input
  → AudioIngress
      → decode / normalize / resample / VAD / turn coordination
  → RuntimeSession
  → Streaming STT
  → Transcript Privacy (when required by policy)
  → Streaming LLM
  → Authorized Tool Execution (when configured)
  → Streaming TTS
  → Audio Output
```

Kegryn owns sequencing, interruption, session state, provider orchestration,
tool authorization, and output delivery. Provider adapters implement discrete
STT, LLM, and TTS contracts.

The provider registry in `agent.py` selects a constructor for
each role before resolving organization credentials. Trusted application code
can inject a registry. Agent configuration supplies approved provider names,
model IDs, and credential references.

| Role | Default providers |
| --- | --- |
| Streaming STT | AssemblyAI, Deepgram |
| LLM | Gemini, OpenAI |
| TTS | Deepgram, OpenAI |

## Session concurrency

`Runtime` owns active sessions and waits for cleanup before reusing an ID.
The gRPC service tracks media assignments, leases, and retry identity.
Each session runs one pipeline operation at a time. Ordinary producers await
a FIFO asyncio lock. Speech-start controls bypass that wait, cancel the active
operation, and wait for its cleanup before flushing output.

Run the gRPC host with `python -m runtime.bridge.service`. The container
health check uses the same module with `--probe`.

Each audio consumer uses Silero windows for turn timing. A speech window
starts a turn and 16 consecutive silent windows (512 ms) end it. Provider
transcript segments are collected until the local turn ends. The audio
consumer keeps scoring VAD during responses. At a turn boundary it
sends the resampler tail before STT finalization. A new speech start can
therefore interrupt generation while the caller stays on the same media leg.

Use `Runtime()` without a worker pool. Remove `RUNTIME_WORKERS` from existing
deployments. `RUNTIME_MAX_SESSIONS` continues to limit concurrent calls per
process.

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

### Deploying the audio runtime

Mount `silero_vad/data/silero_vad.onnx` from the **silero-vad 6.3** wheel
using `SILERO_VAD_FILE` in Compose or `SILERO_VAD_MODEL` directly. The
expected SHA-256 is
`f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31`.
Startup verifies the bytes before loading them and runs a silent window at
both supported rates. A checksum or inference failure stops media startup.
Model upgrades require reviewing and changing the pin in `audio/vad.py`.

| Environment variable | Default | Behavior |
| --- | --- | --- |
| `RUNTIME_INPUT_RATE` | 8000 | Native PCMU rate for VAD and STT. Select 16000 for a provider requiring 16 kHz PCM. |
| `RUNTIME_SOXR_QUALITY` | HQ | Input conversion only. Accepts QQ, LQ, MQ, HQ, VHQ. |
| `RUNTIME_VAD_CONCURRENCY` | 4 | Concurrent ONNX batches per process, from 1 to 64. |
| `RUNTIME_PRIVACY_CONCURRENCY` | 2 | Dedicated Presidio threads and isolated analyzer pairs, from 1 to 8. Each pair loads a spaCy model. |

RTP output uses one HQ filter per response and carries partial packets
between TTS chunks. Bind `finish=leg.finish` for normal response completion
and `flush=leg.flush` for interruption. Completion drains the filter before
padding the final packet. Interruption discards pending and queued audio.

### Measuring audio latency

From the repository root, run the following with the runtime environment
active and generated bindings available.

```sh
python -m pytest -qs runtime/tests/test_audio_decoding.py -k resampling_latency
SILERO_VAD_MODEL=/path/to/silero_vad.onnx VOICE_TEST_PCMU=/path/to/speech.ulaw \
  python -m pytest -qs runtime/tests/test_vad_offload.py -k concurrent_telephony_latency
```

For 20 ms packets, local 8 → 16 kHz conversion first emitted samples on
packet 1 for QQ, 4 for LQ and 6 for MQ, HQ and VHQ. Native 8 kHz avoids
conversion and fills a 32 ms Silero window on packet 2. The second benchmark
feeds 100 batches of 32 synchronized calls. It measures normalization and
VAD only. Compare batch p95 with the 20 ms packet interval on your hardware
before selecting concurrency limits.

## Package map

| Package | Responsibility |
| --- | --- |
| `adapters/` | Discrete provider integrations for STT, LLM, and TTS |
| `agent.py` | Agent identity, configuration, and lifecycle |
| `audio/` | Audio formats, decoding, resampling, VAD, ingress, and output |
| `bridge/` | Runtime/control-plane authorization and transport contracts |
| `pipeline/contracts.py` | Typed audio, control, text, and tool frames |
| `pipeline/` | Ordered processing pipeline and canonical voice composition |
| `privacy/` | Transcript PII analysis and anonymization |
| `runtime.py` | Agent registration, session admission, and shutdown |
| `session.py` | Per-call state, sequencing, and lifecycle |
| `telemetry/` | Metrics and tracing |
| `audio/vad.py` | Silero inference and speech turn timing |
| `tests/` | Unit, integration, provider-contract, and opt-in acceptance tests |

## Security and lifecycle invariants

- Audio ingress is the sole owner of decoding, normalization, resampling, and
  VAD for the canonical path.
- Each admitted call has one ordered asyncio consumer and a bounded input
  queue (32 chunks by default). Producers can await capacity. Paced RTP drops
  the incoming packet when that call's queue is full so playout can continue.
  Closing a call discards its backlog and wakes waiting producers.
- Privacy processing runs after STT and before LLM when required by the
  configured security policy. A privacy-processing failure withholds the
  original transcript.
- Every tool invocation must be authorized against current call/session state
  and use a task-scoped, single-use ephemeral token.
- Session sequencing, turn coordination, interruption,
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
