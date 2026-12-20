from __future__ import annotations

import asyncio
import logging
from collections.abc import Coroutine
from typing import Any

from ..telemetry.metrics import MetricRegistry

LOGGER = logging.getLogger(__name__)


def supervise(
    work: Coroutine[Any, Any, None], name: str, metrics: MetricRegistry
) -> asyncio.Task[None]:
    """Observe failures even when the initiating RPC has already been cancelled."""

    def finished(task: asyncio.Task[None]) -> None:
        if task.cancelled():
            return
        error = task.exception()
        if error is not None:
            metrics.counter("runtime_task_failures_total", {"task": name}).increment()
            LOGGER.error("Runtime task %s failed (%s)", name, type(error).__name__)

    task = asyncio.create_task(work, name=name)
    task.add_done_callback(finished)
    return task
