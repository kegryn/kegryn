"""Adaptive worker admission, independent of control-plane readiness."""

import asyncio
import os
import time
from pathlib import Path

from ..telemetry.metrics import MetricRegistry
from ..transports.input import AudioInput


def cpu_budget() -> float:
    cores = float(
        len(os.sched_getaffinity(0)) if hasattr(os, "sched_getaffinity") else os.cpu_count() or 1
    )
    try:
        quota, period = Path("/sys/fs/cgroup/cpu.max").read_text().split()
        if quota != "max" and int(quota) > 0 and int(period) > 0:
            return min(cores, int(quota) / int(period))
    except (OSError, ValueError):
        pass
    return cores


def cpu_usage() -> tuple[str, float]:
    # Include sibling workers sharing a Linux cgroup quota.
    try:
        for line in Path("/sys/fs/cgroup/cpu.stat").read_text().splitlines():
            if line.startswith("usage_usec "):
                return "group", int(line.split()[1]) / 1e6
    except (OSError, ValueError):
        pass
    return "process", time.process_time()


def host_usage() -> tuple[int, int, float]:
    """Read host CPU ticks and memory pressure, including sibling containers."""
    busy = total = 0
    memory = 0.0
    try:
        with Path("/proc/stat").open() as stats:
            ticks = [int(v) for v in stats.readline().split()[1:9]]
        # Guest time is already included in user and nice time.
        total = sum(ticks)
        busy = total - ticks[3] - ticks[4]
    except (OSError, ValueError, IndexError):
        busy = total = 0
    try:
        fields = dict(line.split(":", 1) for line in Path("/proc/meminfo").read_text().splitlines())
        memory = 1 - int(fields["MemAvailable"].split()[0]) / int(fields["MemTotal"].split()[0])
    except (OSError, KeyError, ValueError, IndexError, ZeroDivisionError):
        pass
    try:
        root = Path("/sys/fs/cgroup")
        limit = int((root / "memory.max").read_text())
        current = int((root / "memory.current").read_text())
        # Reclaimable inactive file cache should not block new calls.
        stats = dict(line.split() for line in (root / "memory.stat").read_text().splitlines())
        memory = max(memory, (current - int(stats.get("inactive_file", 0))) / limit)
    except (OSError, ValueError, ZeroDivisionError):
        pass
    return busy, total, memory


def usage():
    return cpu_usage(), host_usage()


class Capacity:
    def __init__(self, metrics: MetricRegistry):
        self.cpu_percent = 0
        self.paused = False
        self._healthy = 0
        self._timeouts = metrics.counter("runtime_privacy_timeouts_total")
        self._previous_timeouts = self._timeouts.value
        self._cpu = metrics.gauge("runtime_cpu_percent")
        self._host_cpu = metrics.gauge("runtime_host_cpu_percent")
        self._memory = metrics.gauge("runtime_memory_pressure_percent")
        self._paused = metrics.gauge("runtime_admission_paused")

    def sample(
        self, cpu: float, pressure: float, lag: float, *, host_cpu: float = 0, memory: float = 0
    ) -> None:
        self.cpu_percent = min(100, max(0, round(cpu * 100)))
        timeouts = self._timeouts.value
        missed = timeouts > self._previous_timeouts
        self._previous_timeouts = timeouts
        self._host_cpu.set(round(host_cpu * 100))
        self._memory.set(round(memory * 100))
        load = max(cpu, host_cpu)
        if missed or load >= 0.90 or memory >= 0.90 or pressure >= 0.75 or lag >= 0.1:
            self.paused = True
        if self.paused:
            healthy = (
                not missed and load < 0.70 and memory < 0.80 and pressure < 0.25 and lag < 0.05
            )
            self._healthy = self._healthy + 1 if healthy else 0
            if self._healthy >= 3:
                self.paused = False
                self._healthy = 0
        self._cpu.set(self.cpu_percent)
        self._paused.set(int(self.paused))

    async def monitor(self, source: AudioInput) -> None:
        budget = await asyncio.to_thread(cpu_budget)
        (kind, previous), (busy, total, _) = await asyncio.to_thread(usage)
        last = time.monotonic()
        while True:
            await asyncio.sleep(1)
            (current, value), (used, ticks, memory) = await asyncio.to_thread(usage)
            now = time.monotonic()
            elapsed = now - last
            cpu = (
                (value - previous) / elapsed / budget
                if current == kind and value >= previous
                else 0
            )
            host_cpu = (
                (used - busy) / (ticks - total) if busy and ticks > total and used >= busy else 0
            )
            self.sample(cpu, source.pressure, elapsed - 1, host_cpu=host_cpu, memory=memory)
            kind, previous, last = current, value, now
            busy, total = used, ticks
