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
offers and dialog events to Go over mTLS on `server:8091`. RTPengine exchanges
20 ms mono 8 kHz PCMU audio directly with Python.

ACK activates the call and BYE ends it. Signaling heartbeats expire after
20 seconds and runtime leases after 30 seconds. To stop media immediately,
read `generation` from `GET /sessions/{id}` and send it in the JSON body of
`POST /sessions/{id}/stop`.

The worker publishes `kegryn.event.runtime.session.<state>` and
`kegryn.event.runtime.usage.recorded` through the PostgreSQL outbox.
Deduplicate by event ID. Usage is elapsed session time in milliseconds,
or zero for sessions that never activated.

## Runtime settings

| Variable | Default | Purpose |
| --- | --- | --- |
| `RUNTIME_ENDPOINTS` | `runtime:8090` | Comma-separated worker addresses |
| `RUNTIME_INPUT_RATE` | 8000 | Use 16000 for providers requiring 16 kHz PCM |
| `RUNTIME_SOXR_QUALITY` | HQ | Input resampling quality from QQ to VHQ |
| `RUNTIME_VAD_CONCURRENCY` | 4 | Concurrent ONNX batches per process, 1–64 |
| `RUNTIME_PRIVACY_CONCURRENCY` | 2 | Presidio threads, 1–8, each with its own spaCy model |

Each worker needs an address reachable on the control and media networks.
Sessions stay on the original worker boot. The default limit is 128 sessions
per worker. To override it, pass `RUNTIME_MAX_SESSIONS` into the runtime container.

Build the image from the repository root with
`docker build -f runtime/Dockerfile -t kegryn/runtime .`. For an HTTPS proxy
with a custom CA, add `--secret id=ca_bundle,src=/path/to/combined-ca-bundle.pem`.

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

## External tool execution contract

External actions are disabled by default. To enable them in docker.yaml, set
`ACTION_REGISTRY_FILE` to an absolute path to a private JSON array and
`ACTION_DATA_REGION` to the deployment region. Only the Go server mounts the
file. Each entry requires `organization_id`, an `ext_` action `name`,
`description`, matching `region`, HTTPS `url`, and a unique random `secret`
of at least 32 bytes. Restart the server after registry changes.
Connectors must meet these requirements before activation.

1. Bind one stable business operation ID to the organization, session, task,
   tool, operation and canonical argument digest. Reject reuse with changed
   inputs. Keep this identity across delivery attempts and worker restarts.
2. Recheck the live assignment and permission at dispatch. Atomically consume
   the grant and persist the execution intent before contacting the provider.
   Never persist bearer tokens or return provider credentials to the model.
3. Pass the operation ID as the provider idempotency key. Persist a sanitized
   receipt on confirmed success or a definitive failure on confirmed rejection.
   Duplicate requests read the recorded outcome without repeating the action.
4. Treat lost responses and crashes after dispatch as unknown outcomes.
   Reconcile via provider status or manual review. Never retry an uncertain
   write blindly. Any new dispatch requires fresh authorization, a live call
   and provider deduplication with the original key.
5. On hangup or revocation, stop pending dispatch and cancel in-flight work
   where possible. Cancellation does not undo a provider commit. Reconcile
   outstanding receipts without starting new business actions.

## Usage delivery

Use the stable X-Kegryn-Event-ID header and a fixed consumer name. Commit the
deduplication receipt and accounting effect together before acknowledging.
If using a separate ledger, apply a delta only when a receipt was newly
inserted. A successful conflict-ignoring insert alone cannot establish that.
The lifecycle integration test stores duration directly in the receipt and
replays the outbox publisher with a test transport. It covers database
accounting semantics independently of JetStream and payment settlement.

See [voice reliability exercises](../reliability/README.md) for SIPp, worker profiling, draining, timeouts, tracing and database recovery.
