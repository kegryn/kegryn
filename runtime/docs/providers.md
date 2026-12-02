# Provider Integrations

## Supported model

Kegryn supports provider adapters for discrete, composable operations only:

- **STT:** streaming or turn-scoped speech-to-text.
- **LLM:** text generation and normalized tool-call requests.
- **TTS:** streaming or chunked text-to-speech.

Realtime speech-to-speech (S2S) providers and execution modes are out of scope.
An adapter must not combine speech recognition, language generation, and
speech synthesis into a provider-owned conversation loop.

## Boundary

Provider adapters isolate vendor SDKs and provider-specific behavior from
runtime orchestration. The runtime depends on provider-neutral contracts, not
concrete SDK clients or vendor response types.

Shared processor and provider interfaces live under
`processors/base.py` and `processors/contracts.py`. Provider-specific
implementations belong under `adapters/` and are supplied through explicit
construction or dependency-injection boundaries.

## Responsibilities

An adapter is responsible for:

- Translating one discrete runtime operation into a provider request.
- Translating provider responses and errors into runtime-level results/events.
- Defining and enforcing provider-operation timeouts and cancellation.
- Managing provider client resources within its documented lifecycle.
- Exposing the operation through a provider-neutral contract without leaking
  vendor types into orchestration or session state.

The runtime pipeline is responsible for sequencing STT, privacy processing,
LLM generation, authorized tool execution, and TTS. Adapters must not own
session state, turn coordination, tool authorization, or execution-mode
selection.

## Tool calls

LLM adapters return normalized tool-call requests. They do not execute tools
directly and must not receive tool credentials. Every request is routed
through Kegryn's live-session verification, authorization, and
task-scoped single-use ephemeral-token workflow before the tool gateway
executes it.

## Contract rules

- Keep interfaces small and focused on one operation.
- Make asynchronous behavior and cancellation semantics explicit.
- Normalize provider errors at the adapter boundary.
- Avoid passing SDK objects through frames or session state.
- Inject adapters so tests can use deterministic fakes.
- Document capability differences where providers do not implement identical
  behavior.

## Testing

Test adapters against their contracts, including successful responses,
provider errors, timeout, cancellation, and resource cleanup. Processor tests
should use fakes implementing the same contracts; they should not require live
provider credentials.

No adapter acceptance path should depend on a Realtime S2S API or provider-owned
audio conversation.
