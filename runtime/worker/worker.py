"""Asynchronous worker with bounded admission and session-affine execution."""

from __future__ import annotations

import asyncio
from collections import deque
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
    interrupt: bool = False


class Worker:
    """Runs each session serially while independent sessions progress concurrently."""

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
        self._pending: dict[str, deque[_WorkItem]] = {}
        self._current: dict[str, _WorkItem] = {}
        self._operations: dict[str, asyncio.Task[None]] = {}
        self._cancelled_sessions: set[str] = set()
        self._admissions: dict[str, int] = {}
        self._admissions_idle: dict[str, asyncio.Event] = {}
        self._admission_tasks: dict[str, dict[asyncio.Task[None], _WorkItem]] = {}
        self._total_admissions = 0
        self._all_admissions_idle = asyncio.Event()
        self._all_admissions_idle.set()
        self._stopped = asyncio.Event()
        self._stop_task: asyncio.Task[None] | None = None

    @property
    def state(self) -> WorkerState:
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        return self._lifecycle.failure

    async def start(self) -> None:
        async with self._lock:
            self._lifecycle.start()
            self._task = asyncio.create_task(self._run(), name=f"kegryn-worker-{self.worker_id}")

    async def submit(
        self,
        session_id: str,
        operation: Work,
        *,
        interrupt: bool = False,
        admitted: asyncio.Event | None = None,
    ) -> None:
        """Queue work without holding the lifecycle lock during backpressure."""
        if not session_id:
            raise ValueError("session_id must not be empty")

        loop = asyncio.get_running_loop()
        completion: asyncio.Future[None] = loop.create_future()
        item = _WorkItem(session_id, operation, completion, interrupt)

        async with self._lock:
            if self._lifecycle.state is not WorkerState.RUNNING:
                raise RuntimeError(f"worker {self.worker_id!r} is not accepting work")
            if session_id in self._cancelled_sessions:
                raise asyncio.CancelledError(f"session {session_id!r} was cancelled")
            self._admissions[session_id] = self._admissions.get(session_id, 0) + 1
            self._admissions_idle.setdefault(session_id, asyncio.Event()).clear()
            self._total_admissions += 1
            self._all_admissions_idle.clear()
            put_task = asyncio.create_task(self._queue.put(item))
            self._admission_tasks.setdefault(session_id, {})[put_task] = item

        try:
            await put_task
        except BaseException:
            put_task.cancel()
            await asyncio.gather(put_task, return_exceptions=True)
            if completion.done() and not completion.cancelled():
                completion.result()
            completion.cancel()
            raise
        else:
            if admitted is not None:
                admitted.set()
        finally:
            async with self._lock:
                tasks = self._admission_tasks.get(session_id)
                if tasks is not None:
                    tasks.pop(put_task, None)
                    if not tasks:
                        self._admission_tasks.pop(session_id, None)
                count = self._admissions[session_id] - 1
                if count:
                    self._admissions[session_id] = count
                else:
                    self._admissions.pop(session_id, None)
                    self._admissions_idle[session_id].set()
                self._total_admissions -= 1
                if self._total_admissions == 0:
                    self._all_admissions_idle.set()

        try:
            await asyncio.shield(completion)
        except asyncio.CancelledError:
            completion.cancel()
            async with self._lock:
                if self._current.get(session_id) is item:
                    operation_task = self._operations.get(session_id)
                    if operation_task is not None:
                        operation_task.cancel()
            raise

    async def cancel_session(self, session_id: str) -> None:
        """Cancel active, queued, and backpressured work for one session."""
        async with self._lock:
            self._cancelled_sessions.add(session_id)
            self._discard_queued(session_id)
            pending = self._pending.pop(session_id, deque())
            for item in pending:
                item.completion.cancel()

            current = self._current.get(session_id)
            if current is not None:
                current.completion.cancel()
            operation = self._operations.get(session_id)
            active = self._active.get(session_id)
            admission_idle = self._admissions_idle.get(session_id)
            admission_tasks = tuple(self._admission_tasks.get(session_id, {}))
            for task in admission_tasks:
                task.cancel()

        if operation is not None:
            operation.cancel()
        if admission_tasks:
            await asyncio.gather(*admission_tasks, return_exceptions=True)
        if admission_idle is not None:
            await admission_idle.wait()
        if active is not None:
            active.cancel()
            await asyncio.gather(active, return_exceptions=True)

    async def release_session(self, session_id: str) -> None:
        """Release cancellation bookkeeping after all admissions have settled."""
        async with self._lock:
            admission_idle = self._admissions_idle.get(session_id)
        if admission_idle is not None:
            await admission_idle.wait()
        async with self._lock:
            self._cancelled_sessions.discard(session_id)
            self._admissions_idle.pop(session_id, None)

    async def stop(self) -> None:
        """Stop admission and share one cancellation-safe shutdown operation."""
        async with self._lock:
            if self._stop_task is None:
                self._stop_task = asyncio.create_task(
                    self._stop(),
                    name=f"kegryn-worker-stop-{self.worker_id}",
                )
            stop_task = self._stop_task
        await asyncio.shield(stop_task)

    async def _stop(self) -> None:
        async with self._lock:
            state = self._lifecycle.state
            if state is WorkerState.CREATED:
                self._lifecycle.stop()
                self._stopped.set()
                return
            if state is WorkerState.RUNNING:
                self._lifecycle.begin_stop()
            elif state not in (
                WorkerState.STOPPING,
                WorkerState.STOPPED,
                WorkerState.FAILED,
            ):
                raise RuntimeError(f"cannot stop worker in state {state.value}")

        if state in (WorkerState.STOPPED, WorkerState.FAILED):
            if self._task is not None:
                await self._task
            return

        await self._all_admissions_idle.wait()
        async with self._lock:
            should_signal = self._lifecycle.state is WorkerState.STOPPING
        if should_signal:
            await self._queue.put(None)

        if self._task is not None:
            await self._task
        await self._stopped.wait()

    async def _run(self) -> None:
        try:
            while True:
                item = await self._queue.get()
                try:
                    if item is None:
                        break
                    async with self._lock:
                        if (
                            item.completion.cancelled()
                            or item.session_id in self._cancelled_sessions
                        ):
                            item.completion.cancel()
                            continue

                        pending = self._pending.setdefault(item.session_id, deque())
                        if item.interrupt:
                            operation = self._operations.get(item.session_id)
                            if operation is not None:
                                operation.cancel()
                            pending.appendleft(item)
                        else:
                            pending.append(item)

                        if item.session_id not in self._active:
                            self._active[item.session_id] = asyncio.create_task(
                                self._run_session(item.session_id),
                                name=f"kegryn-session-{item.session_id}",
                            )
                finally:
                    self._queue.task_done()

            if self._active:
                await asyncio.gather(*tuple(self._active.values()))
            if self._lifecycle.state is WorkerState.STOPPING:
                self._lifecycle.stop()
        except asyncio.CancelledError:
            error = RuntimeError(f"worker {self.worker_id!r} execution task was cancelled")
            self._lifecycle.fail(error)
            await self._fail_pending(error)
            raise
        except Exception as error:
            self._lifecycle.fail(error)
            await self._fail_pending(error)
            raise
        finally:
            self._stopped.set()

    async def _run_session(self, session_id: str) -> None:
        try:
            while True:
                async with self._lock:
                    pending = self._pending.get(session_id)
                    if session_id in self._cancelled_sessions:
                        self._cancel_pending(pending)
                        self._pending.pop(session_id, None)
                        self._active.pop(session_id, None)
                        return
                    if not pending:
                        self._pending.pop(session_id, None)
                        self._active.pop(session_id, None)
                        return

                    item = pending.popleft()
                    if item.completion.cancelled():
                        continue
                    self._current[session_id] = item
                    operation = asyncio.create_task(item.operation())
                    self._operations[session_id] = operation

                try:
                    await operation
                except asyncio.CancelledError:
                    item.completion.cancel()
                    lane = asyncio.current_task()
                    if lane is not None and lane.cancelling():
                        raise
                except Exception as error:
                    if not item.completion.done():
                        item.completion.set_exception(error)
                else:
                    if not item.completion.done():
                        item.completion.set_result(None)
                finally:
                    async with self._lock:
                        if self._current.get(session_id) is item:
                            self._current.pop(session_id, None)
                        if self._operations.get(session_id) is operation:
                            self._operations.pop(session_id, None)
        except asyncio.CancelledError:
            async with self._lock:
                self._cancel_pending(self._pending.pop(session_id, None))
                self._active.pop(session_id, None)
                current = self._current.pop(session_id, None)
                self._operations.pop(session_id, None)
                if current is not None:
                    current.completion.cancel()
            raise

    @staticmethod
    def _cancel_pending(pending: deque[_WorkItem] | None) -> None:
        if pending is not None:
            for item in pending:
                item.completion.cancel()

    def _discard_queued(self, session_id: str) -> None:
        retained: list[_WorkItem | None] = []
        while not self._queue.empty():
            item = self._queue.get_nowait()
            self._queue.task_done()
            if item is not None and item.session_id == session_id:
                item.completion.cancel()
            else:
                retained.append(item)
        for item in retained:
            self._queue.put_nowait(item)

    async def _fail_pending(self, error: BaseException) -> None:
        """Fail all admitted work and await every task owned by the worker."""
        async with self._lock:
            admission_items = tuple(
                item for tasks in self._admission_tasks.values() for item in tasks.values()
            )
            admission_tasks = tuple(
                task for tasks in self._admission_tasks.values() for task in tasks
            )
            active_tasks = tuple(self._active.values())
            operation_tasks = tuple(self._operations.values())

            for item in admission_items:
                if not item.completion.done():
                    item.completion.set_exception(error)

            for task in (*admission_tasks, *active_tasks, *operation_tasks):
                task.cancel()

            while not self._queue.empty():
                item = self._queue.get_nowait()
                try:
                    if item is not None and not item.completion.done():
                        item.completion.set_exception(error)
                finally:
                    self._queue.task_done()

            for pending in self._pending.values():
                for item in pending:
                    if not item.completion.done():
                        item.completion.set_exception(error)

            for current in self._current.values():
                if not current.completion.done():
                    current.completion.set_exception(error)

            self._pending.clear()

        owned_tasks = (*admission_tasks, *active_tasks, *operation_tasks)
        if owned_tasks:
            await asyncio.gather(*owned_tasks, return_exceptions=True)

        async with self._lock:
            self._active.clear()
            self._operations.clear()
            self._current.clear()
            self._pending.clear()
