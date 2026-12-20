"""Integration tests for runtime audio ingress and per-session output."""

import asyncio

from runtime.agents.model import Agent, AgentConfig
from runtime.audio.codecs import AudioFormat, SampleFormat
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.pipeline.processor import Processor
from runtime.processors.output import AudioOutputProcessor
from runtime.runtime import Runtime
from runtime.transports.input import AudioInput


class FakeAudioProcessor:
    source_format = AudioFormat(48000, 2, SampleFormat.PCM_S16LE)

    def __init__(self, vad: tuple[VADResult, ...] = (VADResult(0.99, True),) * 3) -> None:
        self.vad = vad
        self.processed: list[tuple[str, bytes]] = []
        self.removed: list[str] = []
        self.closed = False

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        self.processed.append((session_id, data))
        return AudioChunkResult(
            pcm=b"x" * 3072,
            sample_rate=16000,
            channels=1,
            vad=self.vad,
        )

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        return None

    async def remove_session(self, session_id: str) -> None:
        self.removed.append(session_id)

    async def close(self) -> None:
        self.closed = True


class AudioTransform(Processor):
    """Transform ingress audio to make output routing observable."""

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, AudioFrame):
            return (frame,)
        return (
            AudioFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                data=b"generated-audio",
                sample_rate=24000,
                channels=1,
            ),
        )


def test_runtime_routes_audio_ingress_through_session_pipeline_and_output() -> None:
    async def scenario() -> None:
        processor = FakeAudioProcessor()
        audio_input = AudioInput(processor)  # type: ignore[arg-type]
        delivered: list[AudioFrame] = []
        delivered_event = asyncio.Event()

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)
            delivered_event.set()

        runtime = Runtime()
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-audio", name="Audio"))
        pipeline = Pipeline((AudioTransform(), AudioOutputProcessor(output)))
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("call-audio", agent.agent_id)
        await runtime.set_audio_output(session.session_id, output)

        await audio_input.submit("call-audio", b"microphone-pcm")
        await asyncio.wait_for(audio_input.join(), timeout=1.0)
        await asyncio.wait_for(delivered_event.wait(), timeout=1.0)

        assert len(delivered) == 1
        assert delivered[0].data == b"generated-audio"
        assert processor.processed == [("call-audio", b"microphone-pcm")]
        assert delivered[0].sample_rate == 24000
        assert session.last_sequence == 1
        assert (
            runtime.metrics.counter(
                "runtime_frames_processed_total", {"frame_type": "AudioFrame"}
            ).value
            == 1
        )

        await runtime.close()
        assert not runtime.started
        try:
            await audio_input.submit("call-audio", b"late audio")
        except RuntimeError as error:
            assert "closed" in str(error)
        else:
            raise AssertionError("runtime accepted audio after shutdown")

    asyncio.run(scenario())


def test_runtime_audio_ingress_drops_chunks_for_closed_sessions() -> None:
    async def scenario() -> None:
        audio_input = AudioInput(FakeAudioProcessor())  # type: ignore[arg-type]
        runtime = Runtime()
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-drop", name="Audio"))
        await runtime.register_agent(agent, Pipeline(()))
        await runtime.start()
        await audio_input.submit("missing-session", b"audio")
        await asyncio.wait_for(audio_input.join(), timeout=1.0)
        assert runtime.metrics.counter("runtime_frames_processed_total").value == 0
        await runtime.close()

    asyncio.run(scenario())


def test_audio_input_close_unblocks_waiting_producer() -> None:
    async def scenario() -> None:
        audio_input = AudioInput(
            FakeAudioProcessor(),  # type: ignore[arg-type]
            max_queue_size=1,
        )
        audio_input.open_session("call-queue")
        await audio_input.submit("call-queue", b"first")
        producer = asyncio.create_task(audio_input.submit("call-queue", b"second"))
        await asyncio.sleep(0)

        await audio_input.close()
        result = await asyncio.gather(producer, return_exceptions=True)
        assert isinstance(result[0], RuntimeError)
        assert audio_input.discard_pending() == 0
        await audio_input.join()

    asyncio.run(scenario())


def test_audio_input_cancelled_producer_does_not_enqueue_later() -> None:
    async def scenario() -> None:
        audio_input = AudioInput(
            FakeAudioProcessor(),  # type: ignore[arg-type]
            max_queue_size=1,
        )
        queue = audio_input.open_session("call-queue")
        await audio_input.submit("call-queue", b"first")
        producer = asyncio.create_task(audio_input.submit("call-queue", b"second"))
        await asyncio.sleep(0)

        producer.cancel()
        result = await asyncio.gather(producer, return_exceptions=True)
        assert isinstance(result[0], asyncio.CancelledError)

        first = await queue.get()
        assert first.data == b"first"
        queue.chunks.task_done()
        await asyncio.sleep(0)
        assert audio_input.queue_depth == 0
        await audio_input.join()
        await audio_input.close()

    asyncio.run(scenario())


def test_audio_input_exposes_backpressure_and_discard_counts() -> None:
    async def scenario() -> None:
        audio_input = AudioInput(FakeAudioProcessor(), max_queue_size=1)  # type: ignore[arg-type]
        queue = audio_input.open_session("call-queue")
        await audio_input.submit("call-queue", b"first")
        assert audio_input.queue_depth == 1
        blocked = asyncio.create_task(audio_input.submit("call-queue", b"second"))
        await asyncio.sleep(0)
        assert audio_input.backpressure_count == 1
        first = await queue.get()
        assert first.data == b"first"
        queue.chunks.task_done()
        await asyncio.wait_for(blocked, timeout=1.0)
        assert audio_input.queue_depth == 1
        discarded = await audio_input.close()
        assert discarded == 1
        assert audio_input.discarded_count == 1

    asyncio.run(scenario())


def test_blocked_call_does_not_stall_other_calls_or_leak_audio_on_reuse() -> None:
    async def scenario() -> None:
        blocked = asyncio.Event()
        delivered = asyncio.Event()

        class SlowProcessor(FakeAudioProcessor):
            async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
                if data == b"slow":
                    blocked.set()
                    await asyncio.Event().wait()
                return await super().process(session_id, data)

        async def output(frame: AudioFrame) -> None:
            if frame.session_id == "other":
                delivered.set()

        processor = SlowProcessor()
        source = AudioInput(processor, max_queue_size=1)  # type: ignore[arg-type]
        runtime = Runtime()
        runtime.attach_audio_input(source)
        agent = Agent(AgentConfig(agent_id="agent", name="Audio"))
        await runtime.register_agent(
            agent, Pipeline((AudioTransform(), AudioOutputProcessor(output)))
        )
        await runtime.start()
        try:
            for call in ("slow", "other"):
                await runtime.create_session(call, agent.agent_id)
                await runtime.set_audio_output(call, output)
            await source.submit("slow", b"slow")
            await asyncio.wait_for(blocked.wait(), 1)
            assert source.try_submit("slow", b"queued")
            assert source.try_submit("slow", b"overflow")
            waiting = asyncio.create_task(source.submit("slow", b"waiting"))
            assert source.try_submit("other", b"speech")
            await asyncio.wait_for(delivered.wait(), 1)
            assert not waiting.done()
            await asyncio.wait_for(runtime.close_session("slow"), 1)
            assert isinstance(
                (await asyncio.gather(waiting, return_exceptions=True))[0], RuntimeError
            )
            assert source.discarded_count == 2
            await runtime.create_session("slow", agent.agent_id)
            await source.submit("slow", b"fresh")
            await asyncio.wait_for(source.join(), 1)
            assert processor.processed == [("other", b"speech"), ("slow", b"fresh")]
        finally:
            await runtime.close()

    asyncio.run(scenario())


def test_live_overflow_retains_fresh_audio_and_balances_join():
    async def scenario():
        source = AudioInput(FakeAudioProcessor(), max_queue_size=2)
        queue = source.open_session("call")
        for data in (b"old", b"middle", b"new"):
            assert source.try_submit("call", data)
        assert source.discarded_count == source.backpressure_count == 1
        assert source.queue_depth == 2
        for expected in (b"middle", b"new"):
            assert (await queue.get()).data == expected
            queue.chunks.task_done()
        await asyncio.wait_for(source.join(), 1)
        assert source.queue_depth == 0

    asyncio.run(scenario())


def test_expired_live_chunk_never_reaches_processor(monkeypatch):
    async def scenario():
        processor = FakeAudioProcessor()
        source = AudioInput(processor)
        runtime = Runtime()
        runtime.attach_audio_input(source)
        agent = Agent(AgentConfig(agent_id="agent", name="Audio"))
        await runtime.register_agent(agent, Pipeline((AudioTransform(),)))
        async with runtime:
            await runtime.create_session("call", agent.agent_id)
            monkeypatch.setattr(source, "LIVE_MAX_AGE", 0)
            assert source.try_submit("call", b"stale")
            await asyncio.wait_for(source.join(), 1)
            assert not processor.processed
            assert source.discarded_count == 1

    asyncio.run(scenario())


def test_saturated_live_queue_recovers_headroom():
    async def scenario():
        source = AudioInput(FakeAudioProcessor(), max_queue_size=8)
        queue = source.open_session("call")
        for i in range(9):
            assert source.try_submit("call", bytes([i]))
        assert source.pressure == 5 / 8
        for i in range(4, 9):
            assert (await queue.get()).data == bytes([i])
            queue.chunks.task_done()
        await asyncio.wait_for(source.join(), 1)
        assert source.discarded_count == 4
        for _ in range(8):
            await source.submit("call", b"recording")
        assert not source.try_submit("call", b"live")
        assert (await queue.get()).data == b"recording"
        queue.chunks.task_done()
        source.close_session("call")
        await asyncio.wait_for(queue.chunks.join(), 1)

    asyncio.run(scenario())
