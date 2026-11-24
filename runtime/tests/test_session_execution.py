"""Tests for session-affine worker execution and lifecycle cleanup."""

import asyncio

import pytest

from runtime.frames.base import Frame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.session.factory import SessionFactory
from runtime.session.lifecycle import SessionState
from runtime.worker.lifecycle import WorkerState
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


def test_pool_assigns_a_session_to_a_stable_worker() -> None:
    pool = WorkerPool((Worker("worker-0"), Worker("worker-1"), Worker("worker-2")))
    for session_id in ("call-a", "call-b", "call-c"):
        assert pool.worker_for_session(session_id) is pool.worker_for_session(session_id)


def test_session_processes_frames_in_sequence_and_closes() -> None:
    async def scenario() -> None:
        processor = RecordingProcessor()
        worker_instances = (Worker("worker-0"), Worker("worker-1"))
        workers = WorkerPool(worker_instances)
        await workers.start()
        factory = SessionFactory(Pipeline((processor,)), workers)
        session = await factory.create("call-1", "agent-1")

        for sequence in range(3):
            frame = TextFrame(session_id="call-1", sequence=sequence, text=str(sequence))
            result = await session.process(frame)
            assert result == (frame,)

        assert processor.sequences == [0, 1, 2]
        assert session.last_sequence == 2
        await factory.close("call-1")
        assert session.state is SessionState.CLOSED
        assert len(factory.sessions) == 0
        await workers.stop()
        assert all(worker.state is WorkerState.STOPPED for worker in worker_instances)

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


def test_closing_session_cancels_active_and_queued_work() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=4)
        await worker.start()
        started = asyncio.Event()

        async def blocked_operation() -> None:
            started.set()
            await asyncio.Event().wait()

        active = asyncio.create_task(worker.submit("call-3", blocked_operation))
        await started.wait()
        queued = asyncio.create_task(worker.submit("call-3", blocked_operation))
        await asyncio.sleep(0)
        await worker.cancel_session("call-3")

        results = await asyncio.gather(active, queued, return_exceptions=True)
        assert all(isinstance(result, asyncio.CancelledError) for result in results)
        await worker.stop()
        assert worker.state is WorkerState.STOPPED

    asyncio.run(scenario())
