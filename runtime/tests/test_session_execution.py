"""Concurrency and ordering regression tests for sessions."""

import asyncio

import pytest
from runtime.pipeline.contracts import (
    AudioFrame,
    ControlFrame,
    Frame,
    PipelineContext,
    Processor,
    TextFrame,
)
from runtime.pipeline.llm import LLMGenerationProcessor
from runtime.pipeline.voice import Pipeline
from runtime.session import RuntimeSession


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


def test_cancelled_session_close_waiter_does_not_cancel_cleanup() -> None:
    async def scenario() -> None:
        entered = asyncio.Event()
        release = asyncio.Event()
        ended: list[str] = []

        class Cleanup(RecordingProcessor):
            async def on_session_end(self, session_id: str) -> None:
                entered.set()
                await release.wait()
                ended.append(session_id)

        session = RuntimeSession("a", "agent", Pipeline((Cleanup(),)))
        session.start()
        closing = asyncio.create_task(session.close())
        await asyncio.wait_for(entered.wait(), 1)
        closing.cancel()
        with pytest.raises(asyncio.CancelledError):
            await closing
        assert session.state.value == "closing"
        release.set()
        await asyncio.wait_for(session.close(), 1)
        assert ended == ["a"]
        assert session.state.value == "closed"

    asyncio.run(scenario())


def test_repeated_interrupts_preserve_cancellation_cleanup() -> None:
    async def scenario() -> None:
        entered = asyncio.Event()
        cleaning = asyncio.Event()
        release = asyncio.Event()
        completed = asyncio.Event()

        class SlowCancellation(RecordingProcessor):
            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                if frame.sequence == 0:
                    entered.set()
                    try:
                        await asyncio.Event().wait()
                    finally:
                        cleaning.set()
                        await release.wait()
                        completed.set()
                return await super().process(frame, context)

        processor = SlowCancellation()
        session = RuntimeSession("a", "agent", Pipeline((processor,)))
        session.start()
        active = submit(session, 0)
        await asyncio.wait_for(entered.wait(), 1)
        first = asyncio.create_task(
            session.process(ControlFrame(session_id="a", sequence=1, action="user_turn_started"))
        )
        await asyncio.wait_for(cleaning.wait(), 1)
        second = asyncio.create_task(
            session.process(ControlFrame(session_id="a", sequence=2, action="user_turn_started"))
        )
        await asyncio.sleep(0)
        release.set()
        await asyncio.wait_for(asyncio.gather(first, second), 1)
        assert completed.is_set()
        assert active.cancelled()
        assert processor.sequences == [1, 2]
        await session.close()

    asyncio.run(scenario())
