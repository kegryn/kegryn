"""Concurrency and ordering regression tests for session workers."""

import asyncio

import pytest

from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.processors.generation import LLMGenerationProcessor
from runtime.session.factory import SessionFactory
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class RecordingProcessor(Processor):
    def __init__(self) -> None:
        self.sequences: list[int] = []

    async def process(
        self, frame: Frame, context: PipelineContext
    ) -> tuple[Frame, ...]:
        self.sequences.append(frame.sequence)
        return (frame,)


def test_queue_backpressure_does_not_block_session_cancellation() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=1)
        await worker.start()
        started = asyncio.Event()
        release = asyncio.Event()

        async def blocked() -> None:
            started.set()
            await release.wait()

        active = asyncio.create_task(worker.submit("call-a", blocked))
        await started.wait()
        queued = asyncio.create_task(worker.submit("call-b", blocked))
        await asyncio.sleep(0)
        waiting = asyncio.create_task(worker.submit("call-c", blocked))
        await asyncio.sleep(0)

        await asyncio.wait_for(worker.cancel_session("call-c"), timeout=1.0)
        release.set()
        await asyncio.gather(active, queued, return_exceptions=True)
        result = await asyncio.gather(waiting, return_exceptions=True)
        assert isinstance(result[0], asyncio.CancelledError)
        await worker.stop()

    asyncio.run(scenario())


def test_worker_runs_independent_sessions_concurrently() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=4)
        await worker.start()
        first_started = asyncio.Event()
        second_started = asyncio.Event()
        release = asyncio.Event()

        async def first() -> None:
            first_started.set()
            await release.wait()

        async def second() -> None:
            second_started.set()
            await release.wait()

        first_task = asyncio.create_task(worker.submit("call-a", first))
        await first_started.wait()
        second_task = asyncio.create_task(worker.submit("call-b", second))
        await asyncio.wait_for(second_started.wait(), timeout=1.0)
        release.set()
        await asyncio.gather(first_task, second_task)
        await worker.stop()

    asyncio.run(scenario())


def test_worker_preserves_order_within_a_session() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=8)
        await worker.start()
        order: list[int] = []
        gate = asyncio.Event()

        async def first() -> None:
            await gate.wait()
            order.append(1)

        async def second() -> None:
            order.append(2)

        first_task = asyncio.create_task(worker.submit("call-a", first))
        await asyncio.sleep(0)
        second_task = asyncio.create_task(worker.submit("call-a", second))
        await asyncio.sleep(0)
        gate.set()
        await asyncio.gather(first_task, second_task)
        assert order == [1, 2]
        await worker.stop()

    asyncio.run(scenario())


def test_interrupt_preempts_active_session_operation() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=4)
        await worker.start()
        started = asyncio.Event()
        cancelled = asyncio.Event()
        interrupted = asyncio.Event()

        async def long_operation() -> None:
            started.set()
            try:
                await asyncio.Event().wait()
            except asyncio.CancelledError:
                cancelled.set()
                raise

        async def interrupt_operation() -> None:
            interrupted.set()

        active = asyncio.create_task(worker.submit("call-a", long_operation))
        await started.wait()
        preempt = asyncio.create_task(
            worker.submit("call-a", interrupt_operation, interrupt=True)
        )
        await asyncio.wait_for(interrupted.wait(), timeout=1.0)
        assert cancelled.is_set()
        result = await asyncio.gather(active, return_exceptions=True)
        assert isinstance(result[0], asyncio.CancelledError)
        await preempt
        await worker.stop()

    asyncio.run(scenario())


def test_session_rejects_non_monotonic_frame_sequences() -> None:
    async def scenario() -> None:
        workers = WorkerPool((Worker("worker-0"),))
        await workers.start()
        factory = SessionFactory(Pipeline(()), workers)
        session = await factory.create("call-2", "agent-1")
        await session.process(TextFrame(session_id="call-2", sequence=4, text="first"))
        with pytest.raises(ValueError, match="monotonically"):
            await session.process(TextFrame(session_id="call-2", sequence=4, text="duplicate"))
        await factory.close("call-2")
        await workers.stop()

    asyncio.run(scenario())


def test_session_interrupt_cancels_in_flight_generation() -> None:
    async def scenario() -> None:
        class BlockingModel:
            def __init__(self) -> None:
                self.started = asyncio.Event()
                self.cancelled = asyncio.Event()

            async def generate(
                self, prompt: str, *, session_id: str, agent_id: str
            ) -> str:
                self.started.set()
                try:
                    await asyncio.Event().wait()
                except asyncio.CancelledError:
                    self.cancelled.set()
                    raise

        class PassThrough(Processor):
            async def process(
                self, frame: Frame, context: PipelineContext
            ) -> tuple[Frame, ...]:
                return (frame,)

        workers = WorkerPool((Worker("worker-0"),))
        await workers.start()
        model = BlockingModel()
        pipeline = Pipeline((LLMGenerationProcessor(model), PassThrough()))
        factory = SessionFactory(pipeline, workers)
        session = await factory.create("call-3", "agent-1")
        user = TextFrame(
            session_id="call-3",
            sequence=1,
            text="hello",
            is_final=True,
            role="user",
        )
        generation = asyncio.create_task(session.process(user))
        await model.started.wait()

        interruption = ControlFrame(
            session_id="call-3",
            sequence=2,
            action="user_turn_started",
        )
        await session.process(interruption)
        assert model.cancelled.is_set()
        assert generation.done()
        await factory.close("call-3")
        await workers.stop()

    asyncio.run(scenario())
