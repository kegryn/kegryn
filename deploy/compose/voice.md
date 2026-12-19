# Voice setup

[Back to setup](README.md) · [Runtime development](../../runtime/README.md)

## Runtime files

Set both paths in the root `.env`. Container UID 10001 needs read access.

| Variable | File |
| --- | --- |
| `SILERO_VAD_FILE` | `silero_vad/data/silero_vad.onnx` from the `silero-vad==6.3` wheel |
| `RUNTIME_PROVIDERS_FILE` | JSON file containing `{}` for managed credentials |

Keep local secrets outside the checkout. For mounted credentials, nest the
JSON keys by organization UUID, provider and credential reference. The leaf
value is the API key.

Startup verifies the [pinned SHA-256](../../runtime/audio/vad.py) and tests
inference at both supported sample rates. A failed check prevents media startup.

## Route an inbound call

Use an active inbound trunk with PCMU and a voice-enabled E.164 number.
All requests below use the same organization under `/v1`.

1. Check `GET /providers` for supported roles and verification capabilities.
2. As an owner or admin, send `name`, `provider` and `api_key` to
   `POST /provider-credentials`. Save the returned credential ID.
3. Send `name`, `instructions` and `model_configuration` to `POST /agents`.
   Each of `stt`, `llm` and `tts` needs a provider, model and `credential_id`.
   Confirm the agent reports `ready: true`.
4. Send `agent_id` to `PUT /numbers/{id}/agent`. Use GET on the same path
   to check the assignment or DELETE to remove it.
5. Place a test call and verify audio in both directions.

Use `PATCH /agents/{id}` to update the agent. Supply all three stages when
changing models. For in-place key rotation, send `api_key` to
`POST /provider-credentials/{id}/rotate`. Use `POST /provider-credentials/{id}/verify`
to recheck access. Revocation blocks new calls until the affected bindings
are repaired.

## Agent tools

`GET /agents/{id}/tools` lists permissions. The read-only `call_status` tool
starts disabled. Send `{"enabled":true}` to `PUT /agents/{id}/tools/call_status`
to enable it for new sessions. Sending `{"enabled":false}` also revokes outstanding
grants. Re-enabling leaves earlier sessions without access.

The tool accepts only `{}`. Go checks the live call and permission at issuance
and execution. Each token is valid once for ten seconds.

## Call lifecycle

The [signaling adapter](../../server/cmd/voice-signaling/main.go) shares the
OpenSIPS network namespace and listens on UDP `127.0.0.1:5070`. It forwards
offers and dialog events to Go on the private signaling interface `172.30.8.2:8091`. RTPengine exchanges
20 ms mono 8 kHz PCMU audio directly with Python.

ACK activates the call and BYE ends it. Signaling heartbeats expire after
20 seconds and runtime leases after 30 seconds. The worker waits for its
first confirmed active lease before processing RTP. It renews every 4–5
seconds and cuts off media 25 seconds after dispatching the last confirmed
renewal. A lost start or stop reply allows one retry on the same assignment
within the caller's deadline.

Recovery scans run on server startup and every five seconds. After a worker
crash, the server fences the expired assignment and settles through the last
confirmed heartbeat. A stop request sets the billing cutoff even when the
reply is lost. Sessions that never activated release their entire hold.
Live media cannot migrate between workers.

To stop media immediately,
read `generation` from `GET /sessions/{id}` and send it in the JSON body of
`POST /sessions/{id}/stop`.

The worker publishes `kegryn.event.runtime.session.<state>` and
`kegryn.event.runtime.usage.recorded` through the PostgreSQL outbox.
Deduplicate by event ID. Usage is elapsed session time in milliseconds,
or zero for sessions that never activated.

## Runtime settings

Configure the [private gRPC credentials](operations.md#private-grpc-credentials) before startup.

| Variable | Default | Purpose |
| --- | --- | --- |
| `RUNTIME_MAX_SESSIONS` | `32` | Per Python worker, including pending starts and sessions still closing. Tune with load tests for your hardware. |
| `RUNTIME_ENDPOINTS` | `runtime-private:8090` | Comma-separated worker addresses |
| `RUNTIME_INPUT_RATE` | 8000 | Use 16000 for providers requiring 16 kHz PCM |
| `RUNTIME_SOXR_QUALITY` | QQ | 8 to 16 kHz input only. QQ uses cubic interpolation for low latency. LQ, MQ, HQ and VHQ add filter buffering. Native 8 kHz bypasses conversion. |
| `RUNTIME_VAD_CONCURRENCY` | 4 | Concurrent ONNX batches per process, 1–64 |
| `RUNTIME_VAD_THRESHOLD` | 0.5 | Silero speech probability threshold, strictly between 0 and 1 |
| `RUNTIME_VAD_MIN_SPEECH_MS` | 96 | Consecutive speech to open a turn, 32–512 ms |
| `RUNTIME_VAD_BARGE_IN_MS` | 160 | Minimum consecutive speech during generation or playback, 32–512 ms |
| `RUNTIME_VAD_PRE_ROLL_MS` | 160 | Audio retained before speech begins, 0–500 ms |
| `RUNTIME_VAD_MIN_SILENCE_MS` | 320 | Silence after short answers, 96 ms up to the configured maximum |
| `RUNTIME_VAD_MAX_SILENCE_MS` | 512 | Maximum silence after sustained speech, up to 512 ms |
| `RUNTIME_PRIVACY_TIMEOUT_MS` | 500 | Per privacy check including admission, 1–10000 ms |
| `RUNTIME_PRIVACY_CONCURRENCY` | 2 | Presidio threads, 1–8, each with its own spaCy model |

Silero evaluates 32 ms windows. Speech and silence durations round up to whole windows.
During playback the larger of the two speech thresholds applies. Each 160 ms of
voiced audio adds 32 ms to the silence allowance until it reaches the maximum.
Resumed speech resets the silence count. Pre-roll is sample accurate.

Each worker uses separate pools for Silero, input conversion and output conversion.
Each conversion pool runs up to two jobs. Silero yields after eight windows so other
calls can run. Cancelled jobs retain their slot until the native function returns.

Watch `runtime_executor_active`, `runtime_executor_wait_seconds` and
`runtime_executor_backpressure_total` by pool. The worker samples
`runtime_event_loop_lag_seconds` every 100 ms and increments
`runtime_event_loop_stalls_total` for samples delayed by at least 20 ms.
`runtime_task_failures_total` groups background failures by task type.

Each worker needs an address reachable on the control and media networks.
Sessions stay on the original worker boot. Workers accept new calls until draining begins.

Build the image from the repository root with
`docker build -f runtime/Dockerfile -t kegryn/runtime .`. For an HTTPS proxy
with a custom CA, add `--secret id=ca_bundle,src=/path/to/combined-ca-bundle.pem`.

## Runtime privacy

The worker checks final English transcripts before model requests, nested tool
arguments before authorization and execution, and tool results before continuation.
It checks complete model replies before synthesis and history. This buffers streaming
text until the final event to catch secrets split across deltas. The first audio
packet can therefore arrive later. A failed or timed-out check withholds the payload.
The STT provider receives the original audio. Redaction is heuristic and does
not cover agent configuration or provider protocol identifiers.

## Conversation lifetime

The OpenAI and Gemini streaming adapters receive instructions through their
system fields. The runtime retains up to eight completed turns and 32 KiB of
serialized message history per session in memory. Each turn includes the
transcript after any configured privacy processing, tool exchanges and the
assistant reply. The current request and provider framing are outside this
budget. Older turns are evicted whole. A turn larger than the budget clears
the history to avoid resuming from stale context.

Generation completion means the final model event passed through the pipeline.
It does not guarantee that the caller heard every queued audio frame. Failed
or interrupted generations do not enter history. Session close cancels active
processing and clears history. Provider retention policies apply separately.

## Usage delivery

Use the stable X-Kegryn-Event-ID header and a fixed consumer name. Commit the
deduplication receipt and accounting effect together before acknowledging.
If using a separate ledger, apply a delta only when a receipt was newly
inserted. A successful conflict-ignoring insert alone cannot establish that.

See [voice reliability exercises](../reliability/README.md) for SIPp, worker profiling, draining, timeouts, tracing and database recovery.
