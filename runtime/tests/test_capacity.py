import pytest
from runtime.sessions.capacity import Capacity
from runtime.telemetry.metrics import MetricRegistry


@pytest.mark.parametrize("pressure", [(0.9, 0, 0), (0, 0.75, 0), (0, 0, 0.1)])
def test_pause_and_resume_require_sustained_recovery(pressure):
    capacity = Capacity(MetricRegistry())
    capacity.sample(*pressure)
    assert capacity.paused
    for cpu in (0.3, 0.3, 0.8, 0.4, 0.4):
        capacity.sample(cpu, 0, 0)
        assert capacity.paused
    capacity.sample(0.4, 0, 0)
    assert not capacity.paused
    assert capacity.cpu_percent == 40


def test_privacy_timeout_pauses_until_healthy_again():
    metrics = MetricRegistry()
    capacity = Capacity(metrics)
    metrics.counter("runtime_privacy_timeouts_total").increment()
    capacity.sample(0.1, 0, 0)
    assert capacity.paused
    for _ in range(3):
        capacity.sample(0.1, 0, 0)
    assert not capacity.paused


def test_fractional_cpu_quota_and_process_fallback(monkeypatch):
    from runtime.sessions import capacity

    monkeypatch.setattr(capacity.Path, "read_text", lambda path: "50000 100000")
    assert capacity.cpu_budget() == 0.5
    monkeypatch.setattr(capacity.Path, "read_text", lambda path: "usage_usec 2500000")
    assert capacity.cpu_usage() == ("group", 2.5)
    monkeypatch.setattr(capacity.Path, "read_text", lambda path: "invalid")
    assert capacity.cpu_budget() >= 1
    assert capacity.cpu_usage()[0] == "process"


@pytest.mark.parametrize("pressure", [{"memory": 0.91}, {"host_cpu": 0.95}])
def test_shared_pressure_closes_idle_worker(pressure):
    metrics = MetricRegistry()
    capacity = Capacity(metrics)
    capacity.sample(0.05, 0, 0, **pressure)
    assert capacity.paused
    assert capacity.cpu_percent == 5
    for _ in range(4):
        capacity.sample(0.1, 0, 0, memory=0.82)
        assert capacity.paused
    for _ in range(3):
        capacity.sample(0.1, 0, 0, memory=0.75)
    assert not capacity.paused
