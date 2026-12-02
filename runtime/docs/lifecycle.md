# Runtime Lifecycle

## Ownership model

The runtime coordinates application-level execution, while individual
components own narrower resources and state.

| Scope | Responsibility |
| --- | --- |
| Runtime | Process-level startup, composition, admission, and shutdown |
| Agent | Agent definition and configuration used to create sessions |
| Session | Conversation state, bound I/O, and session-scoped resources |
| Worker | Serialized execution and admission for assigned session work |
| Pipeline | Processing of frames for the single composable execution path |
| Processor | Stage-local state and provider operations it owns |
| Adapter | Provider client resources and provider-specific lifecycle |

The implementation is authoritative for exact construction and teardown order.
This document describes ownership boundaries; it does not introduce a new
lifecycle abstraction.

## Session execution

A session is associated with an agent and assigned to a worker. Incoming audio
and control frames are admitted to the session's execution lane so operations
for that session can be ordered. Different sessions may execute concurrently,
subject to worker and provider capacity.

The `RealtimeSession` class name refers to a live call session with ordered
frame processing and interruption support. It does **not** represent a
Realtime speech-to-speech provider or execution mode. The session runs the
same Kegryn-owned composable STT → LLM → TTS pipeline as every other call.

Session-scoped state must not leak between sessions. Sequence allocation,
interruption, output flushing, and cleanup must all be scoped to the correct
session.

## Cancellation and interruption

Barge-in invalidates obsolete assistant generation or synthesis work for the
affected session. Cancellation must propagate through worker operations,
processors, and provider adapters. A cancelled operation must not emit stale
audio after a newer turn has taken ownership of the output.

Cancellation is not complete merely because a task was marked cancelled:
owned tasks and provider resources must be awaited or otherwise deterministically
settled.

## Failure and shutdown

Worker failure handling must settle both queued work and active work. Active
session lanes and operation tasks must be cancelled and awaited before the
worker is considered fully stopped.

Shutdown should stop new admission, then drain or cancel in-flight work
according to an explicit policy, and finally close session, processor, adapter,
and transport resources in ownership order.

Reconnect must not revive stale tasks or reuse invalid session state. Resource
cleanup should be idempotent where repeated teardown is possible.

## Validation

Lifecycle tests should cover normal close, cancellation, worker failure,
provider failure, reconnect, concurrent sessions, and shutdown while operations
are active. Assert that tasks settle and resources close, not only that status
flags change.
