# Kegryn Runtime

The runtime is the Python execution layer for voice sessions. It provides one
execution model: a Kegryn-orchestrated, streaming **STT → LLM → TTS** pipeline.

Realtime speech-to-speech (S2S) execution is not supported. Providers integrate
through discrete speech-to-text, language-model, and text-to-speech contracts;
Kegryn retains control of the session and execution loop.

## Runtime status

The runtime contains reusable execution components and a canonical voice
pipeline. The service entrypoint is not yet a complete call-execution service:
provider composition, the RTPengine media bridge, and session lifecycle RPC
integration remain incomplete. See [Completion](COMPLETION.md) for acceptance
criteria and outstanding work.

## Quick start

Build the runtime container from the repository root:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

Run the runtime test suite:

```sh
cd runtime
uv run pytest
```

## Package map

| Package | Responsibility |
| --- | --- |
| `adapters/` | Discrete provider integrations for STT, LLM, and TTS |
| `agents/` | Agent definitions and agent-scoped configuration |
| `audio/` | Audio formats, decoding, normalization, ingress, and output |
| `bridge/` | Runtime/control-plane communication |
| `frames/` | Typed messages exchanged by runtime stages |
| `pipeline/` | Fixed composable voice execution and stage wiring |
| `privacy/` | Transcript privacy processing |
| `processors/` | Speech, language, and authorized tool stages |
| `session/` | Session state and lifecycle |
| `telemetry/` | Runtime metrics and tracing |
| `turns/` | Turn detection and coordination |
| `utils/` | Small shared runtime utilities |
| `worker/` | Per-session work scheduling and execution |
| `tests/` | Runtime unit and integration tests |

## Execution and security invariants

- Kegryn owns the execution loop and the order STT → privacy → LLM → tools →
  TTS.
- Provider adapters implement discrete provider-neutral contracts; they do
  not own session orchestration.
- Every tool invocation is authorized against current session/call state and
  uses a task-scoped, single-use ephemeral token.
- Audio ingress is the sole owner of decoding, normalization, and VAD for the
  canonical path.
- Session sequencing, turn coordination, interruption, worker lifecycle, and
  output delivery remain runtime responsibilities.
- No Realtime S2S adapter, session mode, or fallback execution path is part of
  the runtime contract.

## Documentation

- [Architecture](docs/architecture.md) — package responsibilities and
  dependency boundaries.
- [Pipeline](docs/pipeline.md) — the canonical execution path.
- [Providers](docs/providers.md) — discrete provider contracts and adapters.
- [Lifecycle](docs/lifecycle.md) — runtime, agent, session, and worker ownership.
- [Operations](docs/operations.md) — configuration, deployment, health, and
  troubleshooting.
- [Completion](COMPLETION.md) — structural, functional, and operational
  acceptance criteria.

## Development conventions

- Keep runtime implementation imports package-relative.
- Keep provider-specific types inside adapters.
- Inject dependencies at construction/composition boundaries.
- Keep privacy processing in `runtime/privacy/`; do not duplicate it under
  `processors/`.
- Keep event-loop configuration in the service entrypoint. The service may
  select uvloop while application code continues to use asyncio APIs.
- Do not introduce parallel packages or duplicate lifecycle owners.
