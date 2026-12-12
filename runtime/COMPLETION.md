# Runtime Completion

This document defines the evidence required to consider the Kegryn runtime
complete. Structural organization, end-to-end behavior, and operational
reliability are separate milestones.

## Execution model

Kegryn supports exactly one voice execution model:

`Audio Input → Ingress → Session → STT → Privacy → LLM → Authorized Tools → TTS → Audio Output`

The runtime owns this sequence. Provider adapters implement discrete STT,
LLM, and TTS operations. Realtime speech-to-speech (S2S) execution, provider-
owned conversation loops, and S2S fallback modes are not supported.

Streaming STT or streaming TTS does not constitute S2S execution: each remains
a discrete provider operation within the Kegryn-owned pipeline.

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
- [ ] STT, LLM, and TTS provider contracts are explicit and provider-neutral.
- [ ] Runtime, agent, session, pipeline, and processor lifecycle
      ownership is consistent.
- [ ] Provider-specific types do not leak into orchestration.
- [ ] Dependencies are passed through explicit construction boundaries.
- [ ] No Realtime S2S adapter, provider-owned conversation loop, S2S config,
      or alternate S2S execution path exists.
- [ ] Import, formatting, and architecture conventions are checked in CI.

## Functional

The canonical execution must be proven as one composed path:

`Audio Input → Ingress → Session → Voice Pipeline → Audio Output`

The voice-processing path must preserve the intended sequence:

`Turn Handling → Streaming STT → Privacy (when required by policy) → LLM → Authorized Tools → Streaming TTS → Output`

Buffered transcription adapters are separate capabilities and must not be
passed to the canonical streaming voice-pipeline builder. OpenAI's completed-
recording transcription endpoint is one such buffered adapter.

- [ ] A session can be created for a registered agent and bound to audio input
      and output.
- [ ] Ingress emits correctly sequenced frames for the intended session.
- [x] Turn-end controls are dispatched after the audio frame that triggered
      them; regression coverage was added.
- [ ] STT, privacy, language generation, authorized tools, and TTS are exercised
      together in the composed runtime.
- [x] The canonical audio ingress, runtime session, voice pipeline,
      STT, language generation, TTS, and output path has an integration test.
- [ ] Service readiness reflects real runtime and media-bridge configuration.

## Operational

- [x] Per-session frame sequence allocation is atomic across audio and control
      producers.
- [x] AudioIngress is the sole normalization and VAD owner in the canonical
      runtime composition; the downstream voice pipeline consumes normalized
      frames and turn controls without a second VAD pass.
- [x] Barge-in cancels obsolete generation and synthesis work.
- [x] Closing a session cancels active processing and releases waiting producers.
- [ ] Provider operations have bounded timeouts and defined cancellation.
- [ ] Disconnect, reconnect, and shutdown release resources according to a
      documented policy.
- [x] Ingress failures produce session-scoped structured diagnostics without
      logging audio or transcript content.
- [ ] Reliability tests cover concurrent sessions, queue saturation,
      interruption races, provider and process failures, reconnect, and
      shutdown.
- [ ] Load and soak tests establish supported resource and latency bounds.

## Remaining deployment verification

Verify provider construction, production privacy policy, RTPengine media
routing, and session lifecycle RPCs together. The gRPC health service must
remain NOT_SERVING until the runtime is ready.

## Delivery order

1. Complete structural ownership and contract checks.
2. Prove the canonical audio-in to audio-out execution path.
3. Resolve concurrency and lifecycle findings, then validate representative
   workloads.

A milestone is complete only when its acceptance criteria are checked off and
the corresponding tests or operational evidence are linked in the pull request.

## Local verification

### Local integration test

Generate both protobuf bindings and install the runtime dev dependencies.
From `server/`, set `VOICE_TEST_POSTGRES` to a disposable PostgreSQL DSN and
run `go test ./cmd/runtime-pki -run TestVoiceControl -count=1 -v`. This test
uses a transaction-scoped schema, managed test certificates, a Python
subprocess, SIP loopback on port 5070, and UDP media on port 30081.
It emulates the rewritten RTPengine offer and sends an INVITE, ACK and BYE.
Set `SILERO_VAD_MODEL` to the absolute path of the [pinned model](../deploy/compose/README.md#deploying-the-audio-runtime) and `VOICE_TEST_PCMU` to a short raw 8 kHz mono
µ-law speech file to exercise Silero and soxr. Otherwise VAD is simulated.
STT, language generation and synthesis are deterministic fixtures. The
test uses real Presidio and a single-use call-status tool.

### Measuring audio latency

From the repository root, run the following with the runtime environment
active and generated bindings available.

```sh
python -m pytest -qs runtime/tests/test_audio_decoding.py -k resampling_latency
SILERO_VAD_MODEL=/path/to/silero_vad.onnx VOICE_TEST_PCMU=/path/to/speech.ulaw \
  python -m pytest -qs runtime/tests/test_vad_offload.py -k concurrent_telephony_latency
```

For 20 ms packets, local 8 → 16 kHz conversion first emitted samples on
packet 1 for QQ, 4 for LQ and 6 for MQ, HQ and VHQ. Native 8 kHz avoids
conversion and fills a 32 ms Silero window on packet 2. The second benchmark
feeds 100 batches of 32 synchronized calls. It measures normalization and
VAD only. Compare batch p95 with the 20 ms packet interval on your hardware
before selecting concurrency limits.
