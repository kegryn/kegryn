"""Worker isolation, saturation, lifecycle and loop diagnostics."""

import asyncio
import threading

import pytest
from runtime.execution.executor import NativePool
from runtime.execution.tasks import supervise
from runtime.telemetry.export import export
from runtime.telemetry.metrics import MetricRegistry


def test_native_capacity_survives_cancellation_and_shutdown() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        labels = {"pool": "blocked"}
        pool = NativePool("blocked", 1, metrics)
        other = NativePool("independent", 1)
        started = asyncio.Event()
        release = threading.Event()
        loop = asyncio.get_running_loop()
        threads = []

        def block() -> None:
            threads.append(threading.current_thread())
            loop.call_soon_threadsafe(started.set)
            assert release.wait(3)

        first = asyncio.create_task(pool.run(block))
        try:
            await asyncio.wait_for(started.wait(), 1)
            first.cancel()
            with pytest.raises(asyncio.CancelledError):
                await first
            waiting = asyncio.create_task(pool.run(block))
            thread = await asyncio.wait_for(other.run(threading.current_thread), 1)
            assert thread.name.startswith("independent")
            assert await asyncio.wait_for(asyncio.to_thread(lambda: True), 1)
            assert metrics.gauge("runtime_executor_active", labels).value == 1
            assert metrics.counter("runtime_executor_backpressure_total", labels).value == 1
            closing = asyncio.create_task(pool.close())
            await asyncio.sleep(0)
            assert not closing.done()
            release.set()
            with pytest.raises(RuntimeError, match="closed"):
                await waiting
            await asyncio.wait_for(closing, 1)
            assert len(threads) == 1 and not threads[0].is_alive()
            assert metrics.gauge("runtime_executor_active", labels).value == 0
        finally:
            release.set()
            await pool.close()
            await other.close()

    asyncio.run(scenario())


def test_task_failure_is_counted_without_logging_payload(caplog) -> None:
    async def fail() -> None:
        raise ValueError("private transcript")

    async def scenario() -> None:
        metrics = MetricRegistry()
        task = supervise(fail(), "example", metrics)
        with pytest.raises(ValueError):
            await task
        assert metrics.counter("runtime_task_failures_total", {"task": "example"}).value == 1
        assert "private transcript" not in caplog.text

    asyncio.run(scenario())


def test_loop_monitor_without_exporter_stops_on_exit(monkeypatch) -> None:
    monkeypatch.delenv("RUNTIME_METRICS_PORT", raising=False)
    monkeypatch.delenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", raising=False)

    async def scenario() -> None:
        metrics = MetricRegistry()
        lag = metrics.histogram("runtime_event_loop_lag_seconds")
        async with export(metrics):
            await asyncio.sleep(0.15)
            assert lag.snapshot().count >= 1
        assert all(task.get_name() != "loop-lag" for task in asyncio.all_tasks())

    asyncio.run(scenario())
