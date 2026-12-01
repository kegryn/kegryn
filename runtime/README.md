# Kegryn Runtime

The runtime is the Python execution layer for real-time voice sessions. It
coordinates agents, sessions, workers, audio ingress, processing pipelines,
provider adapters, and audio output.

The runtime package is organized by responsibility. The documentation in
[`docs/`](docs/) explains the architecture and the current integration
boundaries.

## Runtime status

The runtime contains reusable execution components and a voice-processing
pipeline. The service entrypoint is not yet a complete call-execution service:
agent/provider composition, the RTPengine media bridge, and session lifecycle
RPC integration remain incomplete. See [Completion](COMPLETION.md) for the
acceptance criteria and outstanding work.

## Quick start

Build the runtime container from the repository root:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

Run the runtime test suite from the runtime project using the repository's
standard Python tooling:

```sh
cd runtime
uv run pytest
```

## Package map

| Package | Responsibility |
| --- | --- |
| `adapters/` | Provider-specific integrations behind runtime contracts |
| `agents/` | Agent definitions and agent-scoped configuration |
| `audio/` | Audio formats, decoding, normalization, ingress, and output primitives |
| `bridge/` | Communication across the runtime/control-plane boundary |
| `frames/` | Typed messages exchanged by pipeline stages |
| `pipeline/` | Pipeline composition and stage wiring |
| `privacy/` | Transcript privacy processing |
| `processors/` | Reusable speech, language, and tool pipeline stages |
| `session/` | Session state and session lifecycle |
| `telemetry/` | Runtime metrics and tracing |
| `turns/` | Turn detection and coordination |
| `utils/` | Small shared runtime utilities |
| `worker/` | Per-session work scheduling and execution |
| `tests/` | Runtime unit and integration tests |

Package ownership and interactions are described in
[Architecture](docs/architecture.md). The distinction between audio
infrastructure and speech-processing stages is covered there and in
[Pipeline](docs/pipeline.md).

## Documentation

- [Architecture](docs/architecture.md) — package responsibilities and dependency
  boundaries.
- [Pipeline](docs/pipeline.md) — audio ingress, turn handling, processing, and
  output.
- [Providers](docs/providers.md) — provider contracts and adapter boundaries.
- [Lifecycle](docs/lifecycle.md) — runtime, agent, session, and worker ownership.
- [Operations](docs/operations.md) — configuration, deployment, health, and
  troubleshooting.
- [Completion](COMPLETION.md) — structural, functional, and operational
  acceptance criteria.

## Development conventions

- Keep runtime implementation imports package-relative.
- Keep provider-specific types inside adapters; expose provider-neutral
  contracts to orchestration and pipeline code.
- Inject dependencies at construction/composition boundaries.
- Keep privacy processing in `runtime/privacy/`; do not duplicate it under
  `processors/`.
- Keep reusable runtime modules independent of process-wide event-loop setup.
  The service entrypoint selects uvloop where supported and retains asyncio
  APIs.
- Do not introduce parallel packages for responsibilities already owned by an
  existing package.
