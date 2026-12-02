# Real-Time Agent Execution

## Decision

The runtime has one execution model: real-time agent execution.

The runtime does not expose a generic processor pipeline or support assembling
independent STT, LLM, and TTS processors into an execution chain. Provider
capabilities are implementation details of an agent execution strategy, not
runtime stages.

## Ownership

A runtime session is bound to one agent execution instance. The agent execution
instance owns the live conversation interaction for that session, including
provider interaction, conversation state, response generation, tool requests,
and assistant output.

The runtime continues to own transport and infrastructure concerns:

- Audio decoding, normalization, ingress, and egress.
- Session creation, sequencing, admission, and lifecycle.
- Turn detection, turn boundaries, and interruption.
- Per-session worker scheduling and cancellation.
- Tool authorization and execution boundaries.
- Privacy policy and processing.
- Frames, metrics, tracing, and service integration.

## Execution contract

The agent boundary must accept runtime events and produce runtime events. It
must be session-scoped, asynchronous, cancellable, and explicitly closable.
It must not expose a generic `process(frame, context) -> frames` stage contract
or depend on an ordered collection of processors.

The concrete protocol and migration of runtime dispatch are implemented in
the following changes in this PR. The contract must preserve session identity
and frame ordering, propagate cancellation, and make cleanup idempotent.

## Provider boundary

Provider adapters remain provider-specific integrations. They may implement
native real-time audio conversations or provide lower-level capabilities used
internally by an agent implementation. Neither strategy changes the runtime
execution contract, and neither is exposed as a composable processor pipeline.

## Migration constraints

- Preserve audio ingress/egress and normalized audio frame semantics.
- Preserve atomic per-session sequence reservation and worker admission.
- Preserve turn-end ordering and immediate interruption behavior.
- Preserve privacy enforcement before sensitive content reaches downstream
  providers or tools.
- Preserve tool authorization before gateway execution.
- Preserve task cancellation, session cleanup, and worker shutdown guarantees.
- Remove obsolete pipeline and processor tests when equivalent agent-level
  coverage exists; do not simply delete behavioral coverage.
