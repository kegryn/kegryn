"""Asynchronous worker that executes queued session operations."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from .lifecycle import WorkerLifecycle, WorkerState

Work = Callable[[], Awaitable[None]]


@dataclass(slots=True)
class _WorkItem:
    """A queued operation and the future that reports its completion."""

    session_id: str
    operation: Work
    completion: asyncio.Future[None]


class Worker:
    """Executes queued operations sequentially with bounded backpressure."""

    def __init__(self, worker_id: str, queue_size: int = 100) -> None:
        if not worker_id:
            raise ValueError("worker_id must not be empty")
        if queue_size < 1:
            raise ValueError("queue_size must be positive")
        self.worker_id = worker_id
        self._queue: asyncio.Queue[_WorkItem | None] = asyncio.Queue(maxsize=queue_size)
        self._lifecycle = WorkerLifecycle()
        self._task: asyncio.Task[None] | None = None
        self._lock = asyncio.Lock()
        self._active: dict[str, asyncio.Task[None]] = {}
        self._cancelled_sessions: set[str] = set()

    @property
    def state(self) -> WorkerState:
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        return self._lifecycle.failure

    async def start(self) -> None:
        async with self._lock:
            self._lifecycle.start()
            self._task = asyncio.create_task(
                self._run(), name=f"kegryn-worker-{self.worker_id}"
            )

    async def submit(self, session_id: str, operation: Work) -> None:
        """Queue work and propagate operation errors or caller cancellation."""
        if not session_id:
            raise ValueError("session_id must not be empty")
        loop = asyncio.get_running_loop()
        completion: asyncio.Future[None] = loop.create_future()
        item = _WorkItem(session_id, operation, completion)

        async with self._lock:
            if self._lifecycle.state is not WorkerState.RUNNING:
                raise RuntimeError(f"worker {self.worker_id!r} is not accepting work")
            if session_id in self._cancelled_sessions:
                raise asyncio.CancelledError(f"session {session_id!r} was cancelled")
            await self._queue.put(item)

        try:
            await asyncio.shield(completion)
        except asyncio.CancelledError:
            completion.cancel()
            active = self._active.get(session_id)
            if active is not None:
                active.cancel()
            raise

    async def cancel_session(self, session_id: str) -> None:
        """Cancel active and queued work belonging to a session."""
        async with self._lock:
            self._cancelled_sessions.add(session_id)
            retained: list[_WorkItem | None] = []
            while not self._queue.empty():
                item = self._queue.get_nowait()
                self._queue.task_done()
                if item is not None and item.session_id == session_id:
                    if not item.completion.done():
                        item.completion.cancel()
                else:
                    retained.append(item)
            for item in retained:
                self._queue.put_nowait(item)
            active = self._active.get(session_id)

        if active is not None:
            active.cancel()
            await asyncio.gather(active, return_exceptions=True)

    async def release_session(self, session_id: str) -> None:
        """Release cancellation bookkeeping after session teardown completes."""
        self._cancelled_sessions.discard(session_id)

    async def stop(self) -> None:
        """Stop accepting work and drain queued operations before returning."""
        async with self._lock:
            state = self._lifecycle.state
            if state is WorkerState.CREATED:
                self._lifecycle.stop()
                return
            if state is WorkerState.RUNNING:
                self._lifecycle.begin_stop()
                enqueue_stop = True
            elif state is WorkerState.STOPPING:
                enqueue_stop = False
            elif state in (WorkerState.STOPPED, WorkerState.FAILED):
                return
            else:
                raise RuntimeError(f"cannot stop worker in state {state.value}")
            task = self._task

        if enqueue_stop:
            await self._queue.put(None)
        if task is not None:
            await task
        if self._lifecycle.state is WorkerState.STOPPING:
            self._lifecycle.stop()

    async def _run(self) -> None:
        try:
            while True:
                item = await self._queue.get()
                try:
                    if item is None:
                        return
                    if item.completion.cancelled() or item.session_id in self._cancelled_sessions:
                        if not item.completion.done():
                            item.completion.cancel()
                        continue

                    operation_task = asyncio.create_task(item.operation())
                    self._active[item.session_id] = operation_task
                    try:
                        await operation_task
                    except asyncio.CancelledError:
                        if not item.completion.done():
                            item.completion.cancel()
                        worker_task = asyncio.current_task()
                        if worker_task is not None and worker_task.cancelling():
                            raise
                    except Exception as error:
                        if not item.completion.done():
                            item.completion.set_exception(error)
                    else:
                        if not item.completion.done():
                            item.completion.set_result(None)
                    finally:
                        self._active.pop(item.session_id, None)
                finally:
                    self._queue.task_done()
        except asyncio.CancelledError:
            error = RuntimeError(f"worker {self.worker_id!r} execution task was cancelled")
            self._lifecycle.fail(error)
            self._fail_pending(error)
            raise
        except Exception as error:
            self._lifecycle.fail(error)
            self._fail_pending(error)
            raise

    def _fail_pending(self, error: BaseException) -> None:
        while not self._queue.empty():
            item = self._queue.get_nowait()
            try:
                if item is not None and not item.completion.done():
                    item.completion.set_exception(error)
            finally:
                self._queue.task_done()
