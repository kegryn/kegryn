# Runtime Completion

This document defines the evidence required to consider the Kegryn runtime
complete. Structural organization, end-to-end behavior, and operational
reliability are separate milestones.

## Status

| Milestone | Status | Required evidence |
| --- | --- | --- |
| Structural | In progress | Clear package ownership, explicit contracts and lifecycle boundaries, and architecture checks |
| Functional | Incomplete | A real audio input traverses the composed runtime, produces a response, and reaches session audio output |
| Operational | Incomplete | Deterministic concurrency, interruption, failure, reconnect, cleanup, and load validation |

A merged refactor or passing unit-test suite does not, by itself, complete a
milestone.

## Structural

- [ ] Every package has a documented ownership boundary.
- [ ] Processor and provider contracts are explicit and provider-neutral.
- [ ] Runtime, agent, session, worker, pipeline, and processor lifecycle
      ownership is consistent.
- [ ] Provider-specific types do not leak into orchestration.
- [ ] Dependencies are passed through explicit construction boundaries.
- [ ] Import, formatting, and architecture conventions are checked in CI.

## Functional

Canonical execution must be proven as one composed path:

`Audio Input -> Ingress -> Session -> Worker -> Voice Pipeline -> Audio Output`

The voice-processing path must preserve the intended sequence:

`Turn Handling -> STT -> Privacy (when configured) -> Language Generation -> Tools -> TTS -> Output`

- [ ] A session can be created for a registered agent and bound to audio input
      and output.
- [ ] Ingress emits correctly sequenced frames for the intended session.
- [x] Turn-end controls are dispatched after the audio frame that triggered
      them; regression coverage was added.
- [ ] STT, privacy, language generation, authorized tools, and TTS are exercised
      together in the composed runtime.
- [x] The canonical audio ingress, runtime session, worker, voice pipeline,
      STT, language generation, TTS, and output path has an integration test.
- [ ] Service readiness reflects real runtime and media-bridge configuration.

## Operational

- [ ] Per-session frame sequence allocation is atomic across audio and control
      producers.
- [x] AudioIngress is the sole normalization and VAD owner in the canonical
      runtime composition; the downstream voice pipeline consumes normalized
      frames and turn controls without a second VAD pass.
- [ ] Barge-in cancels obsolete generation and synthesis work.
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

## Open implementation findings

These findings must be closed with code changes and regression evidence; this
document does not imply they are already fixed.

1. **Worker failure cleanup:** active session lanes and operation tasks must be
   cancelled and awaited, not only queued work.
2. **Sequence allocation:** concurrent audio and control producers must reserve
   unique sequence numbers atomically.
3. **Ingress diagnostics:** discarded processing failures need session-scoped
   structured diagnostics and metrics.

## Delivery order

1. Complete structural ownership and contract checks.
2. Prove the canonical audio-in to audio-out execution path.
3. Resolve concurrency and lifecycle findings, then validate representative
   workloads.

A milestone is complete only when its acceptance criteria are checked off and
the corresponding tests or operational evidence are linked in the pull request.
