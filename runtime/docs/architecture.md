# Runtime Architecture

## Purpose

The runtime coordinates voice execution under Kegryn's control. It owns
session state, audio ingress and egress, per-session scheduling, turn
coordination, interruption, privacy enforcement, tool authorization, and
telemetry.

Kegryn has one execution model: a composable streaming
**STT → LLM → TTS** voice pipeline. Realtime speech-to-speech (S2S) execution
is not supported.

## Execution ownership

The execution loop is explicit and Kegryn-owned:

`Audio Input → Ingress → Session/Worker → STT → Privacy → LLM → Authorized Tools → TTS → Audio Output`

Privacy and tool execution are policy-controlled stages. The runtime may
configure privacy processing according to the agent's policy, but tool
authorization is mandatory whenever a model requests a tool.

Provider adapters expose discrete STT, LLM, and TTS capabilities through
provider-neutral contracts. They do not create or control sessions, select
alternate execution modes, or bypass the runtime pipeline.

## Package responsibilities

| Package | Owns | Does not own |
| --- | --- | --- |
| `adapters/` | Vendor SDK integration for discrete STT, LLM, and TTS operations | Session orchestration or S2S execution |
| `agents/` | Agent definitions and agent-scoped configuration | Session scheduling |
| `audio/` | Audio representation, decoding, normalization, ingress, and output primitives | Speech recognition or language generation |
| `bridge/` | Runtime/control-plane communication | Provider implementation details |
| `frames/` | Typed frame and control-message definitions | Pipeline execution |
| `pipeline/` | Canonical composable voice pipeline and stage ordering | Provider-specific clients |
| `privacy/` | Transcript privacy policy and processing | General speech processing |
| `processors/` | Reusable STT, LLM, TTS, and tool stages | Audio transport and session ownership |
| `session/` | Session state, sequencing, and lifecycle | Provider lifecycle policy |
| `telemetry/` | Metrics and tracing | Business decisions |
| `turns/` | Turn state, detection coordination, and turn controls | Provider-specific orchestration |
| `utils/` | Small cross-cutting helpers | Domain workflows |
| `worker/` | Per-session work admission and execution | Pipeline composition |

## Security boundary

The LLM never receives provider credentials or direct access to privileged
tools. A tool request is normalized into a runtime tool-call contract. Before
execution, Kegryn verifies the live session/call state, authorizes the
requested operation, and mints a task-scoped single-use ephemeral token. The
tool gateway validates and consumes that token. Provider adapters cannot
bypass this path.

## Audio ownership

`audio/` handles audio as data and transport: formats, decoding, resampling,
normalization, ingress, and output. Speech processors operate on runtime
frames and implement discrete STT/TTS operations. `turns/` coordinates turn
boundaries and interruption.

Audio ingress is the single owner of stateful normalization and VAD in the
canonical path. The downstream pipeline consumes normalized audio and turn
controls; it must not repeat preprocessing or VAD.

## Dependency direction

Prefer:

`Service / Runtime → Session and Worker → Voice Pipeline → Processor Contracts`

Provider adapters implement provider-neutral contracts and are injected at
composition boundaries. Orchestration must not depend on vendor SDK types.

## Design rules

- Keep package-relative imports within runtime implementation modules.
- Keep contracts provider-neutral and operation-specific.
- Construct and inject dependencies explicitly.
- Keep process-wide event-loop configuration in the service entrypoint.
- Avoid parallel packages and duplicate lifecycle owners.
- Do not add Realtime S2S interfaces, adapters, configuration, or fallback
  execution paths.
- Add architecture tests for stable boundaries that must not regress.
