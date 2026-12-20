from __future__ import annotations

import asyncio
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from functools import partial
from typing import Any

from ..telemetry.metrics import MetricRegistry


class NativePool:
    """One worker-owned executor. Waiting callers retain their own backpressure."""

    def __init__(self, name: str, workers: int, metrics: MetricRegistry | None = None) -> None:
        self._executor = ThreadPoolExecutor(workers, thread_name_prefix=name)
        self._slots = asyncio.BoundedSemaphore(workers)
        self._jobs: set[asyncio.Future[Any]] = set()
        self._closed = False
        registry = metrics or MetricRegistry()
        labels = {"pool": name}
        self._busy = registry.gauge("runtime_executor_active", labels)
        self._wait = registry.histogram("runtime_executor_wait_seconds", labels)
        self._pressure = registry.counter("runtime_executor_backpressure_total", labels)

    @property
    def closed(self) -> bool:
        return self._closed

    async def run[T](self, fn: Callable[..., T], *args: Any, **kwargs: Any) -> T:
        if self._closed:
            raise RuntimeError("executor closed")
        loop = asyncio.get_running_loop()
        started = loop.time()
        if self._slots.locked():
            self._pressure.increment()
        await self._slots.acquire()
        try:
            if self._closed:
                raise RuntimeError("executor closed")
            self._wait.observe(loop.time() - started)
            job = loop.run_in_executor(self._executor, partial(fn, *args, **kwargs))
        except BaseException:
            self._slots.release()
            raise
        self._jobs.add(job)
        self._busy.add(1)
        job.add_done_callback(self._finished)
        return await asyncio.shield(job)

    def _finished(self, job: asyncio.Future[Any]) -> None:
        self._jobs.discard(job)
        self._busy.add(-1)
        self._slots.release()
        if not job.cancelled():
            job.exception()

    async def close(self) -> None:
        self._closed = True
        self._executor.shutdown(wait=False)
        if self._jobs:
            await asyncio.wait(tuple(self._jobs))
        # All native calls have returned. Only idle threads remain to join.
        self._executor.shutdown(wait=True)
