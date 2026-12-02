# Runtime Completion

This document defines the evidence required to consider the Kegryn runtime
complete. Structural organization, end-to-end behavior, and operational
reliability are separate milestones.

## Architectural direction

Kegryn Runtime has one execution model: real-time agent conversations bound to
live sessions. The generic composable STT → LLM → TTS processor pipeline is
being removed. Provider capabilities may be coordinated internally by an
agent implementation, but they are not independently composable runtime
stages.

## Status

| Milestone | Status | Required evidence |
| --- | --- | --- |
| Structural | In progress | Real-time agent execution contract, clear package ownership, explicit lifecycle boundaries, and removal of generic pipeline/processor composition |
| Functional | Incomplete | A live audio session reaches an agent conversation, produces a response, and delivers audio output |
| Operational | Incomplete | Deterministic concurrency, interruption, failure, reconnect, cleanup, and load validation |

A merged refactor or passing unit-test suite does not, by itself, complete a
milestone.

## Structural

- [ ] Every package has a documented ownership boundary.
- [ ] Each live session owns one isolated agent conversation.
- [ ] Agent execution contracts are provider-neutral and streaming-aware.
- [ ] Generic pipeline composition and standalone STT/LLM/TTS processor stages
      are removed.
- [ ] Provider-specific types do not leak into agent execution or runtime frames.
- [ ] Runtime, agent, conversation, session, worker, and adapter lifecycle
      ownership is consistent.
- [ ] Dependencies are passed through explicit construction boundaries.
- [ ] Import, formatting, and architecture conventions are checked in CI.

## Functional

The target execution path is:

`Audio Input -> Audio Ingress -> Session / Worker -> Agent Conversation -> Audio Output`

- [ ] A session can be created for a registered real-time agent.
- [ ] Ingress emits correctly sequenced audio and control events.
- [ ] Agent execution supports streaming input, streaming output, and cancellation.
- [ ] Provider events are mapped to runtime frames without leaking SDK types.
- [ ] Privacy enforcement is applied at the appropriate agent/provider boundary.
- [ ] Tool calls are authorized before gateway execution.
- [ ] Generated audio reaches the session audio output.
- [ ] Native real-time provider integration is covered by an opt-in acceptance test.
- [ ] Service readiness reflects real runtime and media-bridge configuration.

## Operational

- [ ] Per-session frame sequence allocation is atomic across audio and control
      producers.
- [ ] AudioIngress is the sole normalization and VAD owner for the current
      normalized-audio ingress path.
- [ ] Barge-in cancels obsolete agent and provider activity.
- [ ] Worker failure cancels and awaits active lanes and operations, then
      settles queued and pending work.
- [ ] Provider operations have bounded timeouts and defined cancellation.
- [ ] Disconnect, reconnect, and shutdown release resources according to a
      documented policy.
- [ ] Ingress failures produce structured diagnostics without logging audio or
      transcript content.
- [ ] Reliability tests cover concurrent sessions, queue saturation,
      interruption races, provider and worker failures, reconnect, and
      shutdown.
- [ ] Load and soak tests establish supported resource and latency bounds.

## Migration constraints

The refactor must preserve audio ingress/egress, atomic session sequencing,
turn-end ordering, immediate interruption, worker cleanup, privacy enforcement,
tool authorization, metrics, and tracing. Obsolete pipeline tests may be
removed only when equivalent agent-level behavioral coverage exists.

## Delivery order

1. Establish the agent execution contract and move session dispatch to it.
2. Migrate provider and tool behavior behind agent conversations.
3. Remove generic pipeline and processor code and rewrite obsolete tests.
4. Prove the complete audio-in to audio-out agent path.
5. Validate concurrency, lifecycle, and representative workloads.

A milestone is complete only when its acceptance criteria are checked off and
the corresponding tests or operational evidence are linked in the pull request.
