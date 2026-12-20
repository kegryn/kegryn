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
from runtime.telemetry.metrics import HistogramSnapshot, MetricRegistry


class StreamingSynthesizer:
    """Deterministic streaming synthesizer fake."""

    def __init__(self) -> None:
        self.requests: list[str] = []
        self.started = asyncio.Event()
        self.all_started = asyncio.Event()
        self.started_sessions: set[str] = set()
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
        self.started_sessions.add(session_id)
        self.started.set()
        if len(self.started_sessions) >= 2:
            self.all_started.set()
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
                TTSProcessor(synthesizer),
                AudioOutputProcessor(output),
            )
        )
        context = PipelineContext(session_id="call-tts", agent_id="agent-tts")
        metrics = MetricRegistry()
        context.metrics = metrics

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
        samples = {sample.name: sample for sample in metrics.snapshot()}
        synthesis_latency = samples["runtime_provider_request_seconds"].value
        first_audio = samples["runtime_provider_time_to_first_audio_seconds"].value
        assert isinstance(synthesis_latency, HistogramSnapshot)
        assert isinstance(first_audio, HistogramSnapshot)
        assert synthesis_latency.count == 2
        assert first_audio.count == 2
        assert samples["runtime_provider_requests_total"].value == 2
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
                TTSProcessor(synthesizer),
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


def test_tts_session_end_cancels_and_awaits_active_synthesis() -> None:
    async def scenario() -> None:
        synthesizer = StreamingSynthesizer()
        synthesizer.block = True
        processor = TTSProcessor(synthesizer)
        pipeline = Pipeline((processor,))
        context = PipelineContext(session_id="call-cleanup", agent_id="agent-tts")
        response = asyncio.create_task(
            pipeline.process(
                TextFrame(
                    session_id="call-cleanup",
                    sequence=1,
                    text="A response that must be cancelled.",
                    is_final=True,
                    role="assistant",
                ),
                context,
            )
        )
        await asyncio.wait_for(synthesizer.started.wait(), timeout=1.0)

        await asyncio.wait_for(
            processor.on_session_end("call-cleanup"),
            timeout=1.0,
        )
        result = await asyncio.gather(response, return_exceptions=True)
        assert isinstance(result[0], asyncio.CancelledError)
        assert synthesizer.cancelled.is_set()
        assert processor._session_state.active_task("call-cleanup") is None
        await pipeline.close()

    asyncio.run(scenario())


def test_tts_close_cancels_all_active_synthesis_tasks() -> None:
    async def scenario() -> None:
        synthesizer = StreamingSynthesizer()
        synthesizer.block = True
        processor = TTSProcessor(synthesizer)
        pipeline = Pipeline((processor,))
        contexts = [
            PipelineContext(session_id=session_id, agent_id="agent-tts")
            for session_id in ("call-a", "call-b")
        ]
        responses = [
            asyncio.create_task(
                pipeline.process(
                    TextFrame(
                        session_id=context.session_id,
                        sequence=1,
                        text="Stop this synthesis.",
                        is_final=True,
                        role="assistant",
                    ),
                    context,
                )
            )
            for context in contexts
        ]
        await asyncio.wait_for(synthesizer.all_started.wait(), timeout=1.0)
        await asyncio.wait_for(processor.close(), timeout=1.0)
        results = await asyncio.gather(*responses, return_exceptions=True)
        assert all(isinstance(item, asyncio.CancelledError) for item in results)
        assert processor._session_state.active_session_ids() == ()
        await pipeline.close()

    asyncio.run(scenario())


def test_empty_final_delta_finishes_only_after_all_sentences() -> None:
    async def scenario() -> None:
        events: list[str] = []

        async def output(frame: AudioFrame) -> None:
            events.append(frame.data.decode())

        async def finish(sid: str) -> None:
            events.append(f"finish {sid}")

        pipeline = Pipeline((TTSProcessor(StreamingSynthesizer()), AudioOutputProcessor(output)))
        context = PipelineContext("call", "agent", metadata={"audio_output_finish": finish})
        for i, text in enumerate(("One.", "Two.", "")):
            await pipeline.process(
                TextFrame("call", i, text, role="assistant", is_final=not text), context
            )
        assert events == ["One.", "Two.", "finish call"]
        await pipeline.close()

    asyncio.run(scenario())
