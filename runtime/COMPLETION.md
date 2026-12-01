# Runtime Completion

This document defines the completion criteria for the Kegryn Python runtime.
The runtime is complete only when all three milestones below are independently
verified. Structural organization, end-to-end behavior, and production
reliability are separate outcomes.

## Completion status

| Milestone | Status | Completion evidence |
| --- | --- | --- |
| Structural | In progress | Package boundaries, ownership, contracts, and lifecycle responsibilities are audited and covered by architecture checks. |
| Functional | Incomplete | A real audio input can traverse the composed runtime and voice pipeline, produce a response, and reach the session's audio output. |
| Operational | Incomplete | Concurrency, interruption, failure, reconnection, cleanup, and workload behavior pass deterministic reliability and load tests. |

A merged refactor or passing unit-test suite does not, by itself, complete a
milestone.

## 1. Structural completion

Modules, contracts, lifecycle management, workers, processors, and provider
adapters are organized around explicit responsibilities.

Acceptance criteria:

- [ ] Each runtime package has a clear ownership boundary and no duplicate
      responsibility.
- [ ] Public processor and provider contracts are explicit and provider-neutral.
- [ ] Runtime, agent, session, worker, pipeline, and processor lifecycle
      ownership is documented and consistent.
- [ ] Provider adapters implement the shared contracts without leaking vendor
      types into the runtime orchestration layer.
- [ ] Dependencies flow through explicit construction/injection boundaries.
- [ ] Internal imports and formatting conventions are enforced consistently.
- [ ] Architecture tests cover the boundaries that must remain stable.

Structural work must preserve the existing package boundaries unless the audit
identifies a concrete responsibility or dependency violation. Do not create
parallel packages for responsibilities already owned elsewhere.

## 2. Functional completion

Audio must travel through one canonical execution path:

`Audio Input -> Audio Ingress -> Runtime Session -> Worker -> Voice Pipeline
-> Audio Output`

The voice pipeline must preserve this processing order:

`VAD / turn handling -> STT -> Privacy -> Language Generation -> Tools -> TTS
-> Audio Output`

The exact ownership of VAD and audio normalization must be singular and
explicit. Ingress and pipeline stages must not independently normalize or
perform stateful VAD on the same audio stream.

Acceptance criteria:

- [ ] A session can be created for a registered agent and bound to an audio
      input and output.
- [ ] Audio ingress produces correctly sequenced frames for the intended
      session.
- [x] Turn-start and turn-end controls are ordered relative to audio so the
      complete utterance reaches STT. Regression coverage was added in this PR.
- [ ] STT output reaches privacy processing before language generation when
      privacy is configured.
- [ ] Language generation can invoke authorized tools and continue generation
      with tool results.
- [ ] TTS output is emitted through the output bound to the originating session.
- [ ] The actual runtime, worker, pipeline, and input/output composition is
      exercised by an end-to-end integration test.
- [ ] The service reports runtime and media-bridge readiness from real
      configuration rather than hard-coded status values.

The runtime service README currently describes the service as a transport
foundation: agent/provider/pipeline composition, the RTPengine-to-runtime media
bridge, and session lifecycle RPCs are not yet wired into the service. These
are functional integration gaps, not merely documentation tasks.

## 3. Operational completion

The runtime must remain correct under concurrency, interruption, failure,
reconnection, shutdown, and representative production workloads.

Acceptance criteria:

- [ ] Per-session frame sequence allocation is atomic across audio and control
      producers.
- [ ] Turn completion cannot overtake the final audio chunk belonging to that
      turn.
- [ ] Barge-in cancels obsolete generation/synthesis work and flushes only the
      affected session's output.
- [ ] Worker failure cancels and awaits active session lanes and operations,
      then settles queued and pending work.
- [ ] Provider operations have bounded timeouts and cancellation behavior.
- [ ] Session disconnect and reconnect release old resources and restore only
      valid session state.
- [ ] Shutdown stops admission, drains or cancels in-flight work according to
      the documented policy, and closes providers and media resources.
- [ ] Audio ingress failures are observable through structured diagnostics and
      metrics without logging audio or transcript contents.
- [ ] Tests cover simultaneous sessions, queue saturation, interruption races,
      provider failure, worker failure, reconnect, and shutdown.
- [ ] Load and soak tests establish resource bounds and latency/error-rate
      expectations for the supported deployment profile.

## Known issues to resolve

The following issues were identified during the runtime review and must be
verified against the implementation as they are addressed:

1. **Turn-end ordering — addressed in this PR:** ingress now defers turn-end
   controls until the audio frame that produced the VAD detections has been
   forwarded. Integration coverage verifies the dispatch order.
2. **VAD and normalization ownership:** ingress preprocesses audio and detects
   turns, while the canonical voice pipeline also includes a VAD processor.
   The composed path needs one clearly defined owner for stateful
   normalization and VAD.
3. **Worker failure cleanup:** worker failure handling must cancel and await
   active session lanes and operation tasks, not only fail queued work.
4. **Sequence allocation:** audio and control producers can calculate the same
   next sequence unless allocation is reserved atomically.
5. **Ingress diagnostics:** ordinary processing exceptions are counted and
   discarded without sufficient session-scoped diagnostics.

The remaining items are review findings and require regression tests. The
turn-end ordering fix is implemented in this PR; its CI validation is pending.

## Delivery order

Work should proceed in dependency order:

1. **Structural audit:** verify package ownership, contracts, lifecycle
   boundaries, provider adapters, and architecture checks. Make only targeted
   structural changes supported by a concrete violation.
2. **Functional integration:** establish the canonical audio path, resolve VAD
   and normalization ownership, wire service composition and media transport,
   and prove audio-in to audio-out behavior.
3. **Operational hardening:** fix ordering and concurrency hazards, complete
   failure and reconnect cleanup, add observability, and validate under load.

A milestone is complete only when its acceptance criteria are checked off and
the corresponding tests or operational evidence are linked in the pull request.
