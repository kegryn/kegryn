# Runtime Lifecycle

## Ownership model

The runtime coordinates application-level execution, while each component owns
a narrower resource or lifecycle boundary.

| Scope | Responsibility |
| --- | --- |
| Runtime | Process-level startup, composition, admission, and shutdown |
| Agent | Agent definition, configuration, and agent-scoped provider resources |
| Agent conversation | One live session's conversation state and provider activity |
| Session | Session identity, sequencing, admission, and session lifecycle |
| Worker | Serialized execution and admission for assigned session work |
| Adapter | Provider client resources and provider-specific lifecycle |

The runtime opens one agent conversation for each live session. Conversations
must not share mutable turn or conversation state across sessions. Agent-scoped
provider clients may be shared only when the adapter explicitly supports
concurrent isolated sessions.

## Session execution

A session is associated with an agent and assigned to a worker. Incoming audio
and control frames are admitted to the session's execution lane so operations
for that session remain ordered. The worker delivers events to the session's
agent conversation. Different sessions may execute concurrently, subject to
worker and provider capacity.

Sequence allocation, interruption, output flushing, and cleanup must all be
scoped to the correct session.

## Cancellation and interruption

Barge-in invalidates obsolete assistant activity for the affected session.
Cancellation must propagate through worker operations, agent conversation
tasks, and provider adapters. A cancelled operation must not emit stale audio
after a newer turn has taken ownership of the output.

Cancellation is not complete merely because a task was marked cancelled:
owned tasks and provider resources must be awaited or otherwise deterministically
settled.

## Failure and shutdown

Worker failure handling must settle both queued work and active work. Active
session lanes, agent conversation tasks, and provider operations must be
cancelled and awaited before the worker is considered fully stopped.

Shutdown should stop new admission, close sessions and their conversations,
then close agent-scoped provider resources and transport resources in ownership
order. Cleanup should be idempotent where repeated teardown is possible.

Reconnect must not revive stale tasks or reuse invalid session state.

## Validation

Lifecycle tests should cover normal close, cancellation, worker failure,
provider failure, reconnect, concurrent sessions, and shutdown while operations
are active. Assert that tasks settle and resources close, not only that status
flags change.
