"""Tests for incremental TTS and barge-in playback cancellation."""

import asyncio
from collections.abc import AsyncIterator

from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.output import AudioOutputProcessor
from runtime.processors.tts import TTSProcessor


class StreamingSynthesizer:
    """Deterministic streaming synthesizer fake."""

    def __init__(self) -> None:
        self.requests: list[str] = []
        self.started = asyncio.Event()
        self.cancelled = asyncio.Event()
        self.block = False

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        self.requests.append(text)
        self.started.set()
        try:
            if self.block:
                await asyncio.Event().wait()
            yield AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=text.encode(),
                sample_rate=24000,
                channels=1,
            )
        finally:
            self.cancelled.set()

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        raise AssertionError("streaming synthesis should be used")


def test_tts_synthesizes_sentence_chunks_before_final_text_frame() -> None:
    async def scenario() -> None:
        synthesizer = StreamingSynthesizer()
        delivered: list[AudioFrame] = []

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)

        pipeline = Pipeline(
            (
                TTSProcessor(synthesizer),  # type: ignore[arg-type]
                AudioOutputProcessor(output),
            )
        )
        context = PipelineContext(session_id="call-tts", agent_id="agent-tts")

        await pipeline.process(
            TextFrame(
                session_id="call-tts",
                sequence=1,
                text="First sentence. ",
                is_final=False,
                role="assistant",
            ),
            context,
        )
        assert synthesizer.requests == ["First sentence."]
        assert len(delivered) == 1

        await pipeline.process(
            TextFrame(
                session_id="call-tts",
                sequence=2,
                text="Second sentence!",
                is_final=True,
                role="assistant",
            ),
            context,
        )
        assert synthesizer.requests == ["First sentence.", "Second sentence!"]
        assert len(delivered) == 2
        assert [frame.sequence for frame in delivered] == [1, 2]
        await pipeline.close()

    asyncio.run(scenario())


def test_barge_in_cancels_active_synthesis_and_flushes_playback() -> None:
    async def scenario() -> None:
        synthesizer = StreamingSynthesizer()
        synthesizer.block = True
        flushed: list[str] = []

        async def output(frame: AudioFrame) -> None:
            return None

        async def flush(session_id: str) -> None:
            flushed.append(session_id)

        pipeline = Pipeline(
            (
                TTSProcessor(synthesizer),  # type: ignore[arg-type]
                AudioOutputProcessor(output),
            )
        )
        context = PipelineContext(session_id="call-interrupt", agent_id="agent-tts")
        context.metadata["audio_output_flush"] = flush

        response = asyncio.create_task(
            pipeline.process(
                TextFrame(
                    session_id="call-interrupt",
                    sequence=10,
                    text="This response should stop.",
                    is_final=False,
                    role="assistant",
                ),
                context,
            )
        )
        await asyncio.wait_for(synthesizer.started.wait(), timeout=1.0)

        interruption = ControlFrame(
            session_id="call-interrupt",
            sequence=11,
            action="user_turn_started",
        )
        await asyncio.wait_for(
            pipeline.process(interruption, context),
            timeout=1.0,
        )
        result = await asyncio.gather(response, return_exceptions=True)

        assert isinstance(result[0], asyncio.CancelledError)
        assert synthesizer.cancelled.is_set()
        assert flushed == ["call-interrupt"]
        await pipeline.close()

    asyncio.run(scenario())
