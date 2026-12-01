# Runtime Architecture

## Purpose

The runtime coordinates real-time voice execution. It connects session state,
audio transport primitives, per-session work scheduling, processing pipelines,
provider integrations, and output delivery.

The runtime is divided by ownership. A package should own a capability or
lifecycle boundary; it should not duplicate another package's responsibility.

## Package responsibilities

| Package | Owns | Does not own |
| --- | --- | --- |
| `adapters/` | Provider-specific implementations and translation to runtime contracts | Runtime orchestration |
| `agents/` | Agent definitions and agent-scoped configuration | Session scheduling |
| `audio/` | Audio representation, decoding, normalization, ingress and output primitives | Speech recognition or language generation |
| `bridge/` | Runtime/control-plane communication | Provider implementation details |
| `frames/` | Typed frame and control-message definitions | Pipeline execution |
| `pipeline/` | Pipeline construction and stage ordering | Provider-specific clients |
| `privacy/` | Transcript privacy policy and processing | General speech processing |
| `processors/` | Reusable speech, language, and tool stages | Audio transport and session ownership |
| `session/` | Session state and lifecycle | Provider lifecycle policy |
| `telemetry/` | Metrics and tracing | Business decisions |
| `turns/` | Turn state, detection coordination, and turn controls | Provider-specific VAD implementation |
| `utils/` | Small cross-cutting helpers | Domain workflows |
| `worker/` | Per-session work admission and execution | Pipeline composition |

## Audio infrastructure versus speech processors

These packages are related but have different roles:

- `audio/` handles audio as data: formats, decoding, resampling,
  normalization, ingress, and output.
- `processors/speech/` handles speech-oriented pipeline stages such as STT,
  TTS, and speech output.
- `pipeline/` composes processors into an execution graph.
- `turns/` coordinates turn boundaries and interruption controls.

There is an ownership decision still to make explicit in the canonical
composition: audio ingress currently performs preprocessing and VAD-related
work, while the voice pipeline also exposes a VAD processor. The same stream
must not be normalized or passed through stateful VAD twice. Keep this as an
explicit integration issue until the canonical path and its tests establish a
single owner; do not resolve it by adding another package.

## Dependency direction

Prefer this direction:

`Service / Runtime -> Session and Worker -> Pipeline -> Processor Contracts`

Provider adapters implement provider-neutral contracts and are injected at
composition boundaries. The orchestration layer should not depend on vendor
SDK types.

Audio and frame contracts are shared at the boundaries between ingress,
workers, processors, and output. Privacy remains in `privacy/` and is inserted
into the pipeline when configured.

## Design rules

- Keep package-relative imports within runtime implementation modules.
- Keep public contracts provider-neutral.
- Construct and inject dependencies explicitly.
- Keep process-wide event-loop configuration in the service entrypoint.
- Avoid parallel packages or duplicate lifecycle owners.
- Add architecture tests only for stable boundaries that must not regress.
