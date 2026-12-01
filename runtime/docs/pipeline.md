# Audio and Voice Pipeline

## Execution path

The canonical session path is:

`Audio Input -> Audio Ingress -> Runtime Session -> Worker -> Voice Pipeline -> Audio Output`

Ingress consumes raw chunks, normalizes audio, runs VAD, and coordinates turn
boundaries. It dispatches normalized audio frames and turn-control frames into
the runtime session. The worker serializes work for that session. The voice
pipeline performs speech recognition, optional transcript privacy, language
generation, authorized tool execution, synthesis, and output delivery.

## Processing stages

The downstream voice pipeline is conceptually:

1. **STT** — buffer normalized audio frames until a turn ends, then produce a
   transcript frame.
2. **Privacy** — optionally transform final user transcript frames before
   downstream language processing.
3. **Language generation** — generate a response and request tool execution
   when needed.
4. **Tools** — authorize and execute scoped operations, then return results to
   generation.
5. **TTS** — synthesize generated text into audio frames.
6. **Output** — deliver audio frames through the session output.

The exact installed stages are determined by pipeline construction and
configuration. Optional privacy processing is not implied when no privacy
processor is supplied.

## Audio responsibilities

`audio/` owns audio data handling and transport-facing primitives:
decoding, formats, normalization, ingress, and output. The speech processors
consume and produce runtime frames for speech tasks. The pipeline owns
composition and stage order; it should not become a second audio transport
layer.

## VAD and normalization ownership

`AudioIngress` is the single owner of stateful audio normalization and VAD
for the canonical runtime path. It invokes the attached
`StreamingAudioProcessor` once per raw input chunk and passes its normalized
PCM and VAD detections to turn coordination.

`build_voice_pipeline()` deliberately does not install `VADProcessor`.
The downstream pipeline receives normalized `AudioFrame` instances and
turn-control `ControlFrame` instances. This prevents a second resampling and
VAD pass over already-normalized audio.

`VADProcessor` remains available as a standalone processor for compositions
that explicitly own raw audio processing inside a pipeline. It must not be
combined with `AudioIngress` using the same stream.

## Ordering and interruption

Audio frames and turn-control frames have ordering requirements. A turn-end
control must not reach STT before the final audio frame belonging to that turn.
Turn-start interruption remains immediate so obsolete assistant work can be
cancelled before new user audio is processed.

Barge-in must be scoped to the originating session. Cancellation and output
flushing for one session must not affect another session.

## Testing expectations

- Unit-test individual processors and frame transformations.
- Test pipeline stage order and optional stages.
- Test ingress-to-runtime-session-to-worker-to-pipeline composition.
- Assert final audio is delivered through the runtime's session output path.
- Assert one audio normalization/VAD invocation per raw input chunk.
- Include turn-end ordering, interruption, cancellation, and multiple-session
  cases.
