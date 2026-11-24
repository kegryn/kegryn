"""Fixed-size pool for distributing work across runtime workers."""

from collections.abc import Sequence

from .worker import Work, Worker


class WorkerPool:
    """Starts, distributes work across, and shuts down a worker group."""

    def __init__(self, workers: Sequence[Worker]) -> None:
        if not workers:
            raise ValueError("a worker pool requires at least one worker")
        worker_ids = [worker.worker_id for worker in workers]
        if len(worker_ids) != len(set(worker_ids)):
            raise ValueError("worker IDs must be unique")

        self._workers = tuple(workers)
        self._next_worker = 0
        self._started = False

    async def start(self) -> None:
        """Start every worker in the pool."""
        if self._started:
            raise RuntimeError("worker pool is already started")

        started: list[Worker] = []
        try:
            for worker in self._workers:
                await worker.start()
                started.append(worker)
        except Exception:
            for worker in reversed(started):
                await worker.stop()
            raise

        self._started = True

    async def submit(self, session_id: str, operation: Work) -> None:
        """Dispatch an operation using round-robin worker selection."""
        if not self._started:
            raise RuntimeError("worker pool is not started")

        worker = self._workers[self._next_worker]
        self._next_worker = (self._next_worker + 1) % len(self._workers)
        await worker.submit(session_id, operation)

    async def stop(self) -> None:
        """Gracefully stop all workers after their queued work completes."""
        if not self._started:
            raise RuntimeError("worker pool is not started")

        for worker in self._workers:
            await worker.stop()
        self._started = False
