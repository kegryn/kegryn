"""Concurrency and ordering regression tests for session workers."""

import asyncio

import pytest
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.processors.language.generation import LLMGenerationProcessor
from runtime.session import RuntimeSession
from runtime.session.factory import SessionFactory
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


async def _wait_for_event(event: asyncio.Event) -> None:
    await asyncio.wait_for(event.wait(), timeout=5.0)


class RecordingProcessor(Processor):
    def __init__(self) -> None:
        self.sequences: list[int] = []

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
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
        await asyncio.wait_for(started.wait(), timeout=5.0)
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
        await asyncio.wait_for(first_started.wait(), timeout=5.0)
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
        await asyncio.wait_for(started.wait(), timeout=5.0)
        preempt = asyncio.create_task(worker.submit("call-a", interrupt_operation, interrupt=True))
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
        assert isinstance(session, RuntimeSession)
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
        await asyncio.wait_for(model.started.wait(), timeout=5.0)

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


def test_pool_assigns_each_session_to_a_stable_worker() -> None:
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
        session = await factory.create("call-4", "agent-1")

        for sequence in range(3):
            frame = TextFrame(
                session_id="call-4",
                sequence=sequence,
                text=str(sequence),
            )
            assert await session.process(frame) == (frame,)

        assert processor.sequences == [0, 1, 2]
        assert session.last_sequence == 2
        await factory.close("call-4")
        assert session.state.value == "closed"
        assert len(factory.sessions) == 0
        await workers.stop()
        assert all(worker.state.value == "stopped" for worker in worker_instances)

    asyncio.run(scenario())


def test_closing_session_cancels_active_and_queued_work() -> None:
    async def scenario() -> None:
        worker = Worker("worker-0", queue_size=4)
        await worker.start()
        started = asyncio.Event()

        async def blocked_operation() -> None:
            started.set()
            await asyncio.Event().wait()

        active = asyncio.create_task(worker.submit("call-5", blocked_operation))
        await asyncio.wait_for(started.wait(), timeout=5.0)
        queued = asyncio.create_task(worker.submit("call-5", blocked_operation))
        await asyncio.sleep(0)
        await worker.cancel_session("call-5")

        results = await asyncio.gather(active, queued, return_exceptions=True)
        assert all(isinstance(result, asyncio.CancelledError) for result in results)
        await worker.stop()
        assert worker.state.value == "stopped"

    asyncio.run(scenario())


def test_worker_failure_releases_producers_blocked_on_full_queue() -> None:
    async def scenario() -> None:
        worker = Worker("worker-failure", queue_size=1)
        await worker.start()
        active_started = asyncio.Event()

        async def blocked() -> None:
            active_started.set()
            await asyncio.Event().wait()

        active = asyncio.create_task(worker.submit("call-a", blocked))
        await asyncio.wait_for(active_started.wait(), timeout=5.0)
        queued = asyncio.create_task(worker.submit("call-b", blocked))
        await asyncio.sleep(0)
        blocked_admission = asyncio.create_task(worker.submit("call-c", blocked))
        await asyncio.sleep(0)

        assert not blocked_admission.done()
        assert worker._task is not None
        worker._task.cancel()
        await asyncio.gather(worker._task, return_exceptions=True)
        results = await asyncio.wait_for(
            asyncio.gather(active, queued, blocked_admission, return_exceptions=True),
            timeout=1.0,
        )
        assert all(isinstance(item, BaseException) for item in results)
        assert worker.state.value == "failed"

    asyncio.run(scenario())


def test_worker_concurrent_stop_drains_queue_once() -> None:
    async def scenario() -> None:
        worker = Worker("worker-stop-race", queue_size=1)
        await worker.start()
        started = asyncio.Event()
        release = asyncio.Event()

        async def blocked() -> None:
            started.set()
            await release.wait()

        first = asyncio.create_task(worker.submit("call-a", blocked))
        await asyncio.wait_for(started.wait(), timeout=5.0)
        second = asyncio.create_task(worker.submit("call-b", blocked))
        await asyncio.sleep(0)
        stopping = asyncio.gather(worker.stop(), worker.stop(), worker.stop())
        await asyncio.sleep(0)
        release.set()
        await asyncio.wait_for(stopping, timeout=1.0)
        await asyncio.gather(first, second)
        assert worker.state.value == "stopped"

    asyncio.run(scenario())


def test_session_concurrent_audio_and_control_producers_admit_in_order() -> None:
    async def scenario() -> None:
        processor = RecordingProcessor()
        workers = WorkerPool((Worker("worker-sequencing"),))
        await workers.start()
        factory = SessionFactory(Pipeline((processor,)), workers)
        session = await factory.create("call-sequencing", "agent-1")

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

        await factory.close("call-sequencing")
        await workers.stop()

    asyncio.run(scenario())
