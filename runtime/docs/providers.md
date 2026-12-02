# Provider Integrations

## Boundary

Provider adapters isolate vendor SDKs and provider-specific behavior from
real-time agent execution. Adapters translate between vendor protocols and
provider-neutral agent capabilities. Vendor SDK types must not escape the
adapter package.

The real-time agent execution contract is defined in
`agents/execution.py`. A registered agent opens one conversation instance per
live session. The conversation may use a native real-time provider or coordinate
lower-level provider capabilities internally. The runtime does not compose
independent STT, language-model, and TTS stages.

## Responsibilities

An adapter is responsible for:

- Translating agent requests and streaming events to provider protocols.
- Translating provider events and errors into runtime-level frames or results.
- Defining operation timeouts and cancellation behavior.
- Managing provider client resources within their documented lifecycle.
- Exposing only the capabilities required by its owning agent implementation.

Agent execution is responsible for conversation policy, provider selection,
stream coordination, and mapping provider events to runtime events. It must
not leak provider SDK objects into frames or session state.

## Contract rules

- Keep interfaces provider-neutral and focused on real-time capabilities.
- Make streaming, backpressure, timeout, and cancellation semantics explicit.
- Normalize provider errors at the adapter boundary.
- Keep conversation state isolated by session.
- Inject adapters so tests can use deterministic fakes.
- Document capability differences where providers do not implement identical
  behavior.

## Testing

Test adapters for successful streaming, provider errors, timeout,
cancellation, interruption, and resource cleanup. Agent-level tests should
verify complete conversation behavior with deterministic provider fakes.
Tests must not require live provider credentials unless explicitly marked as
opt-in acceptance tests.

The exact provider inventory and service wiring are defined by adapter
implementations and runtime composition. This guide does not assume every
adapter is already integrated into a running real-time agent.
