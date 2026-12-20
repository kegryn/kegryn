"""Concurrency and ordering regression tests for sessions."""

import asyncio

import pytest
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.pipeline.processor import Processor
from runtime.processors.llm import LLMGenerationProcessor
from runtime.sessions.session import RuntimeSession


class RecordingProcessor(Processor):
    def __init__(self) -> None:
        self.sequences: list[int] = []

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        self.sequences.append(frame.sequence)
        return (frame,)


def test_session_rejects_non_monotonic_frame_sequences() -> None:
    async def scenario() -> None:
        session = RuntimeSession("call-2", "agent-1", Pipeline(()))
        session.start()
        assert isinstance(session, RuntimeSession)
        await session.process(TextFrame(session_id="call-2", sequence=4, text="first"))
        with pytest.raises(ValueError, match="monotonically"):
            await session.process(TextFrame(session_id="call-2", sequence=4, text="duplicate"))
        await session.close()

    asyncio.run(scenario())


def test_session_interrupt_cancels_in_flight_generation() -> None:
    async def scenario() -> None:
        class BlockingModel:
            def __init__(self) -> None:
                self.started = asyncio.Event()
                self.cancelled = asyncio.Event()

            async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
                self.started.set()
                try:
                    await asyncio.Event().wait()
                except asyncio.CancelledError:
                    self.cancelled.set()
                    raise

        class PassThrough(Processor):
            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                return (frame,)

        model = BlockingModel()
        pipeline = Pipeline((LLMGenerationProcessor(model), PassThrough()))
        session = RuntimeSession("call-3", "agent-1", pipeline)
        session.start()
        user = TextFrame(
            session_id="call-3",
            sequence=1,
            text="hello",
            is_final=True,
            role="user",
        )
        generation = asyncio.create_task(session.process(user))
        await asyncio.wait_for(model.started.wait(), timeout=5.0)

        interruption = ControlFrame(
            session_id="call-3",
            sequence=2,
            action="user_turn_started",
        )
        await session.process(interruption)
        assert model.cancelled.is_set()
        assert generation.done()
        await session.close()

    asyncio.run(scenario())


def test_session_processes_frames_in_sequence_and_closes() -> None:
    async def scenario() -> None:
        processor = RecordingProcessor()
        session = RuntimeSession("call-4", "agent-1", Pipeline((processor,)))
        session.start()

        for sequence in range(3):
            frame = TextFrame(
                session_id="call-4",
                sequence=sequence,
                text=str(sequence),
            )
            assert await session.process(frame) == (frame,)

        assert processor.sequences == [0, 1, 2]
        assert session.last_sequence == 2
        await session.close()
        assert session.state.value == "closed"

    asyncio.run(scenario())


def test_session_concurrent_audio_and_control_producers_admit_in_order() -> None:
    async def scenario() -> None:
        processor = RecordingProcessor()
        session = RuntimeSession("call-sequencing", "agent-1", Pipeline((processor,)))
        session.start()

        async def submit(index: int) -> tuple[Frame, ...]:
            def build(sequence: int) -> Frame:
                if index % 2:
                    return ControlFrame(
                        session_id="call-sequencing",
                        sequence=sequence,
                        action="user_turn_ended",
                    )
                return AudioFrame(
                    session_id="call-sequencing",
                    sequence=sequence,
                    data=b"audio",
                    sample_rate=16000,
                    channels=1,
                )

            return await session.process_next(build)

        results = await asyncio.gather(*(submit(index) for index in range(64)))
        admitted = [frames[0] for frames in results]

        assert sorted(frame.sequence for frame in admitted) == list(range(64))
        assert processor.sequences == list(range(64))
        assert session.last_sequence == 63
        assert sum(isinstance(frame, AudioFrame) for frame in admitted) == 32
        assert sum(isinstance(frame, ControlFrame) for frame in admitted) == 32

        await session.close()

    asyncio.run(scenario())


class Gate(Processor):
    """Hold one operation while other submissions contend for execution."""

    def __init__(self) -> None:
        self.started = asyncio.Event()
        self.release = asyncio.Event()
        self.seen: list[tuple[str, int]] = []
        self.ended: list[str] = []

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        self.seen.append((frame.session_id, frame.sequence))
        if frame.session_id == "a" and frame.sequence == 0:
            self.started.set()
            await self.release.wait()
        return (frame,)

    async def on_session_end(self, session_id: str) -> None:
        self.ended.append(session_id)


def submit(session: RuntimeSession, sequence: int) -> asyncio.Task[tuple[Frame, ...]]:
    frame = TextFrame(session_id=session.session_id, sequence=sequence, text="hello")
    return asyncio.create_task(session.process(frame))


def test_backpressure_is_local_and_cancelled_waiters_never_run() -> None:
    async def scenario() -> None:
        gate = Gate()
        pipeline = Pipeline((gate,))
        a = RuntimeSession("a", "agent", pipeline)
        b = RuntimeSession("b", "agent", pipeline)
        a.start()
        b.start()
        active = submit(a, 0)
        await gate.started.wait()
        pending = [submit(a, index) for index in range(1, 65)]
        await asyncio.wait_for(submit(b, 0), 1)
        assert gate.seen == [("a", 0), ("b", 0)]
        assert all(not task.done() for task in pending)
        pending[0].cancel()
        gate.release.set()
        results = await asyncio.gather(active, *pending, return_exceptions=True)
        assert isinstance(results[1], asyncio.CancelledError)
        assert gate.seen[2:] == [("a", i) for i in range(2, 65)]
        await asyncio.gather(a.close(), b.close())

    asyncio.run(scenario())


def test_interrupt_preempts_before_waiting_frames() -> None:
    async def scenario() -> None:
        gate = Gate()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()
        active = submit(session, 0)
        await gate.started.wait()
        pending = submit(session, 1)
        await asyncio.sleep(0)
        interrupt = ControlFrame(session_id="a", sequence=2, action="user_turn_started")
        await asyncio.wait_for(session.process(interrupt), 1)
        await pending
        assert active.cancelled()
        assert gate.seen == [("a", 0), ("a", 2), ("a", 1)]
        await session.close()

    asyncio.run(scenario())


def test_concurrent_close_cancels_running_and_waiting_frames_once() -> None:
    async def scenario() -> None:
        gate = Gate()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()
        tasks = [submit(session, i) for i in range(32)]
        await gate.started.wait()
        await asyncio.wait_for(asyncio.gather(session.close(), session.close()), 1)
        results = await asyncio.wait_for(asyncio.gather(*tasks, return_exceptions=True), 1)
        assert all(isinstance(result, asyncio.CancelledError) for result in results)
        assert gate.seen == [("a", 0)]
        assert gate.ended == ["a"]
        with pytest.raises(RuntimeError, match="not active"):
            await submit(session, 32)

    asyncio.run(scenario())


def test_failed_stage_releases_next_submission() -> None:
    class FailsOnce(Processor):
        async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
            if frame.sequence == 0:
                raise ValueError("provider failed")
            return (frame,)

    async def scenario() -> None:
        session = RuntimeSession("a", "agent", Pipeline((FailsOnce(),)))
        session.start()
        first, second = submit(session, 0), submit(session, 1)
        with pytest.raises(ValueError, match="provider failed"):
            await first
        assert (await asyncio.wait_for(second, 1))[0].sequence == 1
        await session.close()

    asyncio.run(scenario())


def test_full_queue_reserves_space_for_interruption_and_preserves_fifo() -> None:
    from runtime.pipeline.worker import PipelineWorker
    from runtime.telemetry.metrics import MetricRegistry

    async def scenario() -> None:
        gate = Gate()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()
        metrics = MetricRegistry()
        session.context.metrics = metrics
        active = submit(session, 0)
        await gate.started.wait()
        limit = PipelineWorker.MAX_PENDING
        pending = [submit(session, i) for i in range(1, limit + 1)]
        await asyncio.sleep(0)
        with pytest.raises(BufferError, match="queue full"):
            await submit(session, limit + 1)
        assert metrics.counter("runtime_pipeline_overflow_total").value == 1
        await session.process(ControlFrame("a", limit + 2, "user_turn_started"))
        await asyncio.gather(*pending)
        assert active.cancelled()
        assert [seq for _, seq in gate.seen] == [0, limit + 2, *range(1, limit + 1)]
        await session.close()

    asyncio.run(scenario())


def test_priority_queue_is_bounded_and_controls_do_not_cancel_each_other() -> None:
    from runtime.pipeline.worker import PipelineWorker

    async def scenario() -> None:
        gate = Gate()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()

        def interrupt(seq: int):
            return asyncio.create_task(session.process(ControlFrame("a", seq, "user_turn_started")))

        active = interrupt(0)
        await gate.started.wait()
        ordinary = submit(session, 1)
        limit = PipelineWorker.MAX_INTERRUPTS
        controls = [interrupt(i) for i in range(2, limit + 2)]
        with pytest.raises(BufferError):
            await interrupt(limit + 2)
        controls[1].cancel()
        await asyncio.sleep(0)
        gate.release.set()
        await asyncio.gather(active, ordinary, *controls, return_exceptions=True)
        assert controls[1].cancelled()
        assert not active.cancelled()
        assert [seq for _, seq in gate.seen] == [0, 2, *range(4, limit + 2), 1]
        await session.close()

    asyncio.run(scenario())


def test_cancelled_close_waiter_does_not_release_session_before_cleanup() -> None:
    async def scenario() -> None:
        cleaning = asyncio.Event()
        release = asyncio.Event()

        class SlowCleanup(Gate):
            async def on_session_end(self, session_id: str) -> None:
                cleaning.set()
                await release.wait()
                await super().on_session_end(session_id)

        gate = SlowCleanup()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()
        active = submit(session, 0)
        await gate.started.wait()
        pending = submit(session, 1)
        closing = asyncio.create_task(session.close())
        await cleaning.wait()
        closing.cancel()
        with pytest.raises(asyncio.CancelledError):
            await closing
        assert active.cancelled() and pending.cancelled()
        assert session.state.value == "closing"
        again = asyncio.create_task(session.close())
        await asyncio.sleep(0)
        assert not again.done()
        release.set()
        await again
        assert gate.ended == ["a"]
        assert session.state.value == "closed"

    asyncio.run(scenario())


def test_pipeline_emitters_are_scoped_and_batches_are_bounded() -> None:
    async def scenario() -> None:
        captured = []

        class Burst(Processor):
            async def process(self, frame, context):
                assert context.emit is not None
                captured.append(context.emit)
                if frame.sequence == 0:
                    return (frame,) * (Pipeline.MAX_STAGE_BATCH + 1)
                await context.emit(frame)
                return ()

        sink = RecordingProcessor()
        session = RuntimeSession("a", "agent", Pipeline((Burst(), sink)))
        session.start()
        with pytest.raises(BufferError, match="batch full"):
            await submit(session, 0)
        with pytest.raises(RuntimeError, match="outside"):
            await captured[0](Frame("a", 0))
        await submit(session, 1)
        assert sink.sequences == [1]
        assert session.context.emit is None
        await session.close()

    asyncio.run(scenario())


def test_interrupt_and_producer_cancellation_wait_for_provider_cleanup() -> None:
    async def scenario() -> None:
        unwinding = asyncio.Event()
        release = asyncio.Event()
        cleaned = asyncio.Event()

        class SlowProvider(Gate):
            async def process(self, frame, context):
                try:
                    return await super().process(frame, context)
                finally:
                    if frame.sequence == 0:
                        unwinding.set()
                        await release.wait()
                        cleaned.set()

        gate = SlowProvider()
        session = RuntimeSession("a", "agent", Pipeline((gate,)))
        session.start()
        active = submit(session, 0)
        await gate.started.wait()
        interrupt = asyncio.create_task(session.process(ControlFrame("a", 1, "user_turn_started")))
        await unwinding.wait()
        active.cancel()
        await asyncio.sleep(0)
        assert not interrupt.done()
        release.set()
        await interrupt
        assert active.cancelled() and cleaned.is_set()
        assert gate.seen == [("a", 0), ("a", 1)]
        await session.close()

    asyncio.run(scenario())


def test_pipeline_shutdown_joins_inflight_stage_and_shared_cleanup() -> None:
    async def scenario() -> None:
        closed = []

        class ClosingGate(Gate):
            async def close(self):
                closed.append("closed")

        gate = ClosingGate()
        pipeline = Pipeline((gate,))
        ctx = PipelineContext("a", "agent")
        work = asyncio.create_task(pipeline.process(Frame("a", 0), ctx))
        await gate.started.wait()
        first = asyncio.create_task(pipeline.close())
        second = asyncio.create_task(pipeline.close())
        await asyncio.sleep(0)
        first.cancel()
        with pytest.raises(asyncio.CancelledError):
            await first
        assert not second.done() and not closed
        with pytest.raises(RuntimeError, match="closed"):
            await pipeline.process(Frame("a", 1), ctx)
        gate.release.set()
        await asyncio.gather(work, second)
        assert closed == ["closed"]

    asyncio.run(scenario())
