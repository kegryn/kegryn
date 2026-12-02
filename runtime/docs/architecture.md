# Runtime Architecture

## Purpose

Kegryn Runtime executes real-time conversational agents over live sessions.
It owns session and media lifecycle, event ordering, turn coordination,
interruption, worker scheduling, and the infrastructure required to connect
agents to providers and authorized tools.

There is one runtime execution model: a session-bound agent conversation.
Independent STT, language-model, and TTS processors are not composable runtime
stages.

## Package responsibilities

| Package | Owns | Does not own |
| --- | --- | --- |
| `adapters/` | Provider-specific clients and protocol translation | Session scheduling or agent lifecycle |
| `agents/` | Agent configuration, execution contracts, and agent lifecycle | Audio transport or worker scheduling |
| `audio/` | Audio formats, decoding, normalization, ingress, and output | Conversation policy |
| `bridge/` | Runtime/control-plane communication and authorization transport | Provider-specific conversation logic |
| `frames/` | Typed runtime events and control messages | Agent orchestration |
| `privacy/` | Privacy policy and transcript/content sanitization | Provider orchestration |
| `session/` | Session identity, sequencing, admission, and lifecycle | Agent reasoning |
| `telemetry/` | Metrics and tracing | Business decisions |
| `turns/` | Turn state, detection coordination, and interruption controls | Provider-specific conversation policy |
| `utils/` | Small cross-cutting helpers | Domain workflows |
| `worker/` | Per-session work admission, ordering, and cancellation | Conversation orchestration |

The existing `pipeline/` and `processors/` packages are legacy execution
infrastructure. They are being removed as responsibilities migrate into the
agent conversation boundary. They are not part of the target architecture.

## Execution ownership

A registered agent exposes an `AgentExecution` factory. Each live session
opens its own `AgentConversation`. The conversation receives ordered runtime
frames and emits runtime frames. It owns provider interaction and the
conversation-level coordination needed to produce assistant responses.

The runtime remains responsible for:

- Decoding, normalizing, and admitting incoming audio.
- Reserving a single monotonic sequence across audio and control events.
- Detecting turns and delivering interruption controls promptly.
- Serializing session work and cancelling obsolete work on interruption.
- Enforcing privacy and tool authorization boundaries.
- Delivering generated audio to the session output.
- Closing conversations and provider resources deterministically.

A conversation is isolated per session. Provider clients may be shared at the
agent level only when their implementation explicitly supports concurrent
sessions and provides safe session isolation.

## Provider boundary

Provider adapters remain vendor-specific. A real-time agent implementation
may use a native real-time audio API or coordinate provider capabilities
internally. These are implementation choices behind `AgentExecution`; the
runtime does not expose an STT → LLM → TTS composition API.

## Dependency direction

The target dependency direction is:

`Service / Runtime -> Session and Worker -> Agent Conversation -> Provider Adapters`

Audio, frames, telemetry, privacy, and tool authorization are infrastructure
boundaries used by the runtime and agent conversation. Vendor SDK types must
not escape provider adapters.

## Design rules

- Keep package-relative imports within runtime implementation modules.
- Keep agent execution contracts provider-neutral.
- Create one conversation instance per live session.
- Preserve session identity and frame ordering across every boundary.
- Propagate cancellation and make conversation cleanup idempotent.
- Keep process-wide event-loop configuration in the service entrypoint.
- Do not introduce generic processor composition or duplicate lifecycle owners.
