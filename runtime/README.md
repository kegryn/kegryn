# Kegryn Runtime

The runtime is the Python execution layer for real-time voice sessions. It owns
session lifecycle, audio transport, turn coordination, worker scheduling, and
the infrastructure used by real-time agents.

The runtime has one execution model: a session-bound real-time agent
conversation. It does not provide a generic STT → LLM → TTS processor pipeline.
See [Real-Time Agent Execution](docs/real-time-agent-execution.md) for the
architecture and migration boundary.

## Runtime status

The real-time-agent-only refactor is in progress. The current implementation
still contains legacy pipeline and processor modules that are being migrated
and removed. The service entrypoint also needs complete agent/provider
composition, RTPengine media bridge integration, and session lifecycle RPC
integration. See [Completion](COMPLETION.md) for the broader acceptance
criteria.

## Quick start

Build the runtime container from the repository root:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

Run the runtime test suite from the runtime project:

```sh
cd runtime
uv run pytest
```

## Package map

| Package | Responsibility |
| --- | --- |
| `adapters/` | Provider-specific integrations |
| `agents/` | Agent configuration, execution contracts, and lifecycle |
| `audio/` | Audio formats, decoding, normalization, ingress, and output |
| `bridge/` | Communication across the runtime/control-plane boundary |
| `frames/` | Typed runtime events and control messages |
| `privacy/` | Transcript and conversation privacy enforcement |
| `session/` | Session state, sequencing, and lifecycle |
| `telemetry/` | Runtime metrics and tracing |
| `turns/` | Turn detection, coordination, and interruption |
| `tools/` | Agent tool authorization and execution |
| `utils/` | Small shared runtime utilities |
| `worker/` | Per-session work admission and execution |
| `tests/` | Runtime unit and integration tests |

The legacy `pipeline/` and `processors/` packages are transitional and are
not part of the target architecture. They will be removed once their
responsibilities have moved behind agent execution and the equivalent behavior
is covered by agent-level tests.

## Documentation

- [Real-Time Agent Execution](docs/real-time-agent-execution.md) — execution
  contract and architectural ownership.
- [Architecture](docs/architecture.md) — package responsibilities and
  dependency boundaries.
- [Providers](docs/providers.md) — provider adapter boundaries.
- [Lifecycle](docs/lifecycle.md) — runtime, agent, session, and worker ownership.
- [Operations](docs/operations.md) — configuration, deployment, health, and
  troubleshooting.
- [Completion](COMPLETION.md) — structural, functional, and operational
  acceptance criteria.

## Development conventions

- Keep runtime implementation imports package-relative.
- Keep provider-specific SDK types inside provider adapters.
- Inject dependencies at explicit agent/session construction boundaries.
- Keep privacy policy in `runtime/privacy/`.
- Keep process-wide event-loop configuration in the service entrypoint.
- Do not reintroduce generic processor composition or independent STT, LLM,
  and TTS runtime stages.
