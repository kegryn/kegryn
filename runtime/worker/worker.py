"""Asynchronous worker that executes queued session operations."""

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
    """Executes session operations sequentially with bounded backpressure."""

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

    @property
    def state(self) -> WorkerState:
        """Return the current lifecycle state."""
        return self._lifecycle.state

    async def start(self) -> None:
        """Start the worker's background execution loop."""
        async with self._lock:
            self._lifecycle.start()
            self._task = asyncio.create_task(
                self._run(),
                name=f"kegryn-worker-{self.worker_id}",
            )

    async def submit(self, session_id: str, operation: Work) -> None:
        """Queue an operation and wait until it completes."""
        if not session_id:
            raise ValueError("session_id must not be empty")

        loop = asyncio.get_running_loop()
        completion: asyncio.Future[None] = loop.create_future()
        item = _WorkItem(session_id, operation, completion)

        async with self._lock:
            if self._lifecycle.state is not WorkerState.RUNNING:
                raise RuntimeError(f"worker {self.worker_id!r} is not accepting work")
            await self._queue.put(item)

        await completion

    async def stop(self) -> None:
        """Stop accepting work and drain queued operations before returning."""
        async with self._lock:
            if self._lifecycle.state is WorkerState.CREATED:
                self._lifecycle.stop()
                return
            if self._lifecycle.state is not WorkerState.RUNNING:
                raise RuntimeError(f"cannot stop worker in state {self.state.value}")

            self._lifecycle.begin_stop()
            await self._queue.put(None)
            task = self._task

        if task is not None:
            await task
        self._lifecycle.stop()

    async def _run(self) -> None:
        while True:
            item = await self._queue.get()
            try:
                if item is None:
                    return

                try:
                    await item.operation()
                except asyncio.CancelledError:
                    if not item.completion.done():
                        item.completion.cancel()
                    raise
                except Exception as error:
                    if not item.completion.done():
                        item.completion.set_exception(error)
                else:
                    if not item.completion.done():
                        item.completion.set_result(None)
            finally:
                self._queue.task_done()
