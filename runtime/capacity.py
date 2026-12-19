"""Adaptive worker admission, independent of control-plane readiness."""

import asyncio
import os
import time
from pathlib import Path

from .audio.ingress import AudioInput
from .telemetry.metrics import MetricRegistry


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


class Capacity:
    def __init__(self, metrics: MetricRegistry):
        self.cpu_percent = 0
        self.paused = False
        self._healthy = 0
        self._timeouts = metrics.counter("runtime_privacy_timeouts_total")
        self._previous_timeouts = self._timeouts.value
        self._cpu = metrics.gauge("runtime_cpu_percent")
        self._paused = metrics.gauge("runtime_admission_paused")

    def sample(self, cpu: float, pressure: float, lag: float) -> None:
        self.cpu_percent = min(100, max(0, round(cpu * 100)))
        timeouts = self._timeouts.value
        missed = timeouts > self._previous_timeouts
        self._previous_timeouts = timeouts
        if missed or cpu >= 0.90 or pressure >= 0.75 or lag >= 0.1:
            self.paused = True
        if self.paused:
            healthy = not missed and cpu < 0.70 and pressure < 0.25 and lag < 0.05
            self._healthy = self._healthy + 1 if healthy else 0
            if self._healthy >= 3:
                self.paused = False
                self._healthy = 0
        self._cpu.set(self.cpu_percent)
        self._paused.set(int(self.paused))

    async def monitor(self, source: AudioInput) -> None:
        budget = await asyncio.to_thread(cpu_budget)
        kind, usage = await asyncio.to_thread(cpu_usage)
        last = time.monotonic()
        while True:
            await asyncio.sleep(1)
            current, value = await asyncio.to_thread(cpu_usage)
            now = time.monotonic()
            elapsed = now - last
            if current == kind and value >= usage:
                self.sample((value - usage) / elapsed / budget, source.pressure, elapsed - 1)
            kind, usage, last = current, value, now
