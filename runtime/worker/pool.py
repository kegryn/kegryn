"""Session-affine worker pool for ordered runtime execution."""

from __future__ import annotations

import asyncio
import hashlib
from collections.abc import Sequence

from .worker import Work, Worker


class WorkerPool:
    """Dispatches every session to one stable worker for its lifetime."""

    def __init__(self, workers: Sequence[Worker]) -> None:
        if not workers:
            raise ValueError("a worker pool requires at least one worker")
        worker_ids = [worker.worker_id for worker in workers]
        if len(worker_ids) != len(set(worker_ids)):
            raise ValueError("worker IDs must be unique")
        self._workers = tuple(workers)
        self._started = False
        self._lock = asyncio.Lock()
        self._stop_task: asyncio.Task[None] | None = None

    @property
    def started(self) -> bool:
        return self._started

    def worker_for_session(self, session_id: str) -> Worker:
        """Return the deterministic worker assignment for a session."""
        if not session_id:
            raise ValueError("session_id must not be empty")
        digest = hashlib.blake2b(session_id.encode(), digest_size=8).digest()
        index = int.from_bytes(digest, "big") % len(self._workers)
        return self._workers[index]

    async def start(self) -> None:
        async with self._lock:
            if self._started:
                raise RuntimeError("worker pool is already started")
            if self._stop_task is not None:
                raise RuntimeError("worker pool cannot restart after shutdown")
            started: list[Worker] = []
            try:
                for worker in self._workers:
                    await worker.start()
                    started.append(worker)
            except Exception:
                await asyncio.gather(*(worker.stop() for worker in reversed(started)))
                raise
            self._started = True

    async def submit(
        self,
        session_id: str,
        operation: Work,
        *,
        interrupt: bool = False,
        admitted: asyncio.Event | None = None,
    ) -> None:
        async with self._lock:
            if not self._started:
                raise RuntimeError("worker pool is not started")
            worker = self.worker_for_session(session_id)
        await worker.submit(
            session_id,
            operation,
            interrupt=interrupt,
            admitted=admitted,
        )

    async def cancel_session(self, session_id: str) -> None:
        """Cancel work for a session without affecting its worker neighbours."""
        await self.worker_for_session(session_id).cancel_session(session_id)

    async def release_session(self, session_id: str) -> None:
        """Release per-session dispatch bookkeeping after teardown."""
        await self.worker_for_session(session_id).release_session(session_id)

    async def stop(self) -> None:
        """Stop workers once; concurrent callers await the same shutdown task."""
        async with self._lock:
            if self._stop_task is None:
                if not self._started:
                    return
                self._started = False
                self._stop_task = asyncio.create_task(
                    self._stop_workers(),
                    name="kegryn-worker-pool-shutdown",
                )
            stop_task = self._stop_task
        await asyncio.shield(stop_task)

    async def _stop_workers(self) -> None:
        """Stop all workers and report every worker cleanup failure."""
        results = await asyncio.gather(
            *(worker.stop() for worker in self._workers),
            return_exceptions=True,
        )
        failures = [result for result in results if isinstance(result, BaseException)]
        if failures:
            raise BaseExceptionGroup(
                "one or more workers failed to stop",
                failures,
            )
