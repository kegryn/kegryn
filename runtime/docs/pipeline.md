# Composable Voice Pipeline

## Canonical execution path

Kegryn has one voice execution model:

`Audio Input → Audio Ingress → Session/Worker → STT → Privacy → LLM → Authorized Tools → TTS → Audio Output`

The runtime owns this execution loop. Providers supply discrete STT, LLM, and
TTS operations; no provider may replace the pipeline with a Realtime
speech-to-speech conversation.

## Processing stages

1. **STT** — consume normalized audio frames and emit transcript frames.
2. **Privacy** — apply configured transcript privacy policy before language
   processing.
3. **LLM** — generate response text and normalized tool-call requests.
4. **Tools** — verify live call/session state, authorize the requested action,
   mint and consume a task-scoped single-use ephemeral token, and return the
   tool result to the LLM.
5. **TTS** — synthesize generated response text into audio frames.
6. **Output** — deliver audio frames through the session's configured output.

The pipeline owns stage order and data flow. Adapters implement individual
provider operations and do not control conversation/session orchestration.

## Audio responsibilities

`audio/` owns audio data handling and transport-facing primitives:
decoding, formats, normalization, ingress, and output. Speech processors
consume and produce runtime frames. The pipeline composes those processors;
it is not a second audio transport layer.

## VAD and normalization ownership

`AudioIngress` is the single owner of stateful audio normalization and VAD
for the canonical runtime path. It invokes the attached
`StreamingAudioProcessor` once per raw input chunk and passes normalized PCM
and VAD detections to turn coordination.

The downstream pipeline receives normalized `AudioFrame` instances and
turn-control `ControlFrame` instances. It must not perform another
normalization or VAD pass over the same stream.

## Ordering and interruption

Audio frames and turn-control frames have ordering requirements. A turn-end
control must not reach STT before the final audio frame belonging to that
turn. Turn-start interruption remains immediate so obsolete assistant work
can be cancelled before new user audio is processed.

Barge-in is scoped to the originating session. Cancellation and output
flushing for one session must not affect another session.

## Testing expectations

- Unit-test individual processors and frame transformations.
- Test pipeline stage order and optional privacy behavior.
- Test ingress-to-session-to-worker-to-pipeline composition.
- Assert final audio is delivered through the session output path.
- Assert one audio normalization/VAD invocation per raw input chunk.
- Include turn-end ordering, interruption, cancellation, and multiple-session
  cases.
- Assert tool requests cannot reach execution without live-session
  verification and a valid single-use token.
- Assert no Realtime S2S adapter or alternate execution mode is registered.
