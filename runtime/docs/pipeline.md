# Audio and Voice Pipeline

## Execution path

The intended session path is:

`Audio Input -> Audio Ingress -> Runtime Session -> Worker -> Voice Pipeline -> Audio Output`

Ingress converts incoming audio into runtime frames and associates them with
the target session. The worker serializes work for that session. The pipeline
passes frames through the configured stages, and output delivers generated
audio to the session's bound output.

## Processing stages

The voice response path is conceptually:

1. **Turn handling** — detect turn boundaries and coordinate interruption and
   turn-control frames.
2. **STT** — convert user speech into transcript frames.
3. **Privacy** — optionally transform final user transcript frames before
   downstream language processing.
4. **Language generation** — generate a response and request tool execution
   when needed.
5. **Tools** — authorize and execute scoped operations, then return results to
   generation.
6. **TTS** — synthesize generated text into audio frames.
7. **Output** — deliver audio frames through the session output.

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

The canonical path must have one owner for stateful VAD and one defined
normalization boundary. Current code has VAD-related behavior in ingress and a
VAD processor available to pipeline composition. Running both on the same
stream risks duplicated state and incompatible audio assumptions.

Treat this as an unresolved integration boundary until an end-to-end test
exercises the actual ingress and `build_voice_pipeline()` composition. Do not
assume that component tests prove this integration.

## Ordering and interruption

Audio frames and turn-control frames have ordering requirements. A turn-end
control must not reach STT before the final audio frame belonging to that turn.
Turn-start interruption may need to be immediate so obsolete assistant work
can be cancelled before new user audio is processed.

Barge-in must be scoped to the originating session. Cancellation and output
flushing for one session must not affect another session.

## Testing expectations

- Unit-test individual processors and frame transformations.
- Test pipeline stage order and optional stages.
- Test ingress-to-worker-to-pipeline composition, not only manually assembled
  processor chains.
- Assert final audio is delivered through the session's actual output.
- Include turn-end ordering, interruption, cancellation, and multiple-session
  cases.
