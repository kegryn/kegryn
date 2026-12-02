"""Failure cleanup and shutdown tests for session-affine workers."""

import asyncio

import pytest
from runtime.worker.lifecycle import WorkerState
from runtime.worker.worker import Worker


def test_worker_shutdown_drains_active_and_pending_work(monkeypatch: pytest.MonkeyPatch) -> None:
    async def scenario() -> None:
        worker = Worker("worker-shutdown")
        first_started = asyncio.Event()
        release_first = asyncio.Event()
        second_started = asyncio.Event()
        release_second = asyncio.Event()
        completed: list[str] = []

        async def first_operation() -> None:
            first_started.set()
            await release_first.wait()
            completed.append("first")

        async def second_operation() -> None:
            second_started.set()
            await release_second.wait()
            completed.append("second")

        await worker.start()
        first = asyncio.create_task(worker.submit("session-1", first_operation))
        await first_started.wait()

        second = asyncio.create_task(worker.submit("session-1", second_operation))
        await asyncio.wait_for(worker._queue.join(), timeout=1.0)

        stopping = asyncio.Event()
        begin_stop = worker._lifecycle.begin_stop

        def signal_stopping() -> None:
            begin_stop()
            stopping.set()

        monkeypatch.setattr(worker._lifecycle, "begin_stop", signal_stopping)
        closing = asyncio.create_task(worker.stop())
        await asyncio.wait_for(stopping.wait(), timeout=1.0)

        assert worker.state is WorkerState.STOPPING
        assert not closing.done()

        release_first.set()
        await second_started.wait()

        assert not closing.done()
        release_second.set()

        await asyncio.wait_for(
            asyncio.gather(first, second, closing),
            timeout=1.0,
        )

        assert completed == ["first", "second"]
        assert worker.state is WorkerState.STOPPED
        assert not worker._active
        assert not worker._operations
        assert not worker._current
        assert not worker._pending

    asyncio.run(scenario())


def test_worker_failure_cancels_owned_tasks_and_settles_admitted_work() -> None:
    async def scenario() -> None:
        worker = Worker("worker-failure")
        failure_ready = asyncio.Event()
        release_failure = asyncio.Event()
        session_a_started = asyncio.Event()
        session_b_started = asyncio.Event()
        session_a_cleaned = asyncio.Event()
        session_b_cleaned = asyncio.Event()

        original_get = worker._queue.get
        get_count = 0

        async def fail_after_three_items():
            nonlocal get_count
            get_count += 1
            if get_count == 4:
                failure_ready.set()
                await release_failure.wait()
                raise RuntimeError("simulated worker loop failure")
            return await original_get()

        worker._queue.get = fail_after_three_items

        async def active_operation(
            started: asyncio.Event,
            cleaned: asyncio.Event,
        ) -> None:
            started.set()
            try:
                await asyncio.Event().wait()
            finally:
                cleaned.set()

        async def pending_operation() -> None:
            raise AssertionError("pending work must not start after worker failure")

        await worker.start()

        submissions = (
            asyncio.create_task(
                worker.submit(
                    "session-a",
                    lambda: active_operation(session_a_started, session_a_cleaned),
                )
            ),
            asyncio.create_task(worker.submit("session-a", pending_operation)),
            asyncio.create_task(
                worker.submit(
                    "session-b",
                    lambda: active_operation(session_b_started, session_b_cleaned),
                )
            ),
        )

        await asyncio.wait_for(failure_ready.wait(), timeout=1.0)
        await asyncio.wait_for(
            asyncio.gather(session_a_started.wait(), session_b_started.wait()),
            timeout=1.0,
        )
        await asyncio.wait_for(worker._queue.join(), timeout=1.0)

        assert len(worker._pending["session-a"]) == 1
        assert set(worker._active) == {"session-a", "session-b"}
        assert set(worker._operations) == {"session-a", "session-b"}

        release_failure.set()

        results = await asyncio.wait_for(
            asyncio.gather(*submissions, return_exceptions=True),
            timeout=1.0,
        )
        await asyncio.wait_for(
            asyncio.gather(worker._task, return_exceptions=True),
            timeout=1.0,
        )

        assert all(isinstance(result, RuntimeError) for result in results)
        assert session_a_cleaned.is_set()
        assert session_b_cleaned.is_set()
        assert worker.state is WorkerState.FAILED
        assert worker.failure == "RuntimeError: simulated worker loop failure"
        assert not worker._active
        assert not worker._operations
        assert not worker._current
        assert not worker._pending
        assert not worker._admission_tasks

        with pytest.raises(RuntimeError, match="cannot start a worker in state failed"):
            await worker.start()

        replacement = Worker("worker-recovered")
        await replacement.start()

        async def recovered_operation() -> None:
            return None

        await replacement.submit("session-recovered", recovered_operation)
        await replacement.stop()

        assert replacement.state is WorkerState.STOPPED

    asyncio.run(scenario())
