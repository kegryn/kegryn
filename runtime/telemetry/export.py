"""Process-owned telemetry for the runtime worker."""

import asyncio
import os
from collections.abc import AsyncIterator, Iterator
from contextlib import asynccontextmanager

from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.trace.sampling import ParentBased, TraceIdRatioBased
from prometheus_client import CollectorRegistry, ProcessCollector, start_http_server
from prometheus_client.core import (
    CounterMetricFamily,
    GaugeMetricFamily,
    HistogramMetricFamily,
    Metric,
)

from ..execution.tasks import supervise
from .metrics import HistogramSnapshot, MetricRegistry


class RuntimeCollector:
    def __init__(self, metrics: MetricRegistry) -> None:
        self.metrics = metrics

    def collect(self) -> Iterator[Metric]:
        families: dict[str, Metric] = {}
        for sample in self.metrics.snapshot():
            family = families.get(sample.name)
            if family is None:
                factory = {
                    "counter": CounterMetricFamily,
                    "gauge": GaugeMetricFamily,
                    "histogram": HistogramMetricFamily,
                }[sample.kind]
                family = factory(
                    sample.name,
                    sample.name.replace("_", " "),
                    labels=[key for key, _ in sample.labels],
                )
                families[sample.name] = family
            values = [value for _, value in sample.labels]
            if isinstance(sample.value, HistogramSnapshot):
                buckets = [
                    ("+Inf" if bound is None else str(bound), count)
                    for bound, count in sample.value.buckets
                ]
                family.add_metric(values, buckets, sample.value.total)
            else:
                family.add_metric(values, sample.value)
        yield from families.values()


async def monitor_loop(metrics: MetricRegistry) -> None:
    lag = metrics.histogram("runtime_event_loop_lag_seconds")
    stalls = metrics.counter("runtime_event_loop_stalls_total")
    loop = asyncio.get_running_loop()
    while True:
        deadline = loop.time() + 0.1
        await asyncio.sleep(0.1)
        delay = max(0, loop.time() - deadline)
        lag.observe(delay)
        if delay >= 0.020:
            stalls.increment()


@asynccontextmanager
async def export(metrics: MetricRegistry) -> AsyncIterator[None]:
    provider = None
    server = None
    monitor = None
    try:
        if os.getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"):
            provider = TracerProvider(
                resource=Resource.create(
                    {
                        "service.name": "kegryn-runtime",
                        "deployment.environment.name": os.getenv("APP_ENV", "development"),
                    }
                ),
                sampler=ParentBased(
                    TraceIdRatioBased(float(os.getenv("TRACE_SAMPLE_RATIO", "0.1")))
                ),
                shutdown_on_exit=False,
            )
            provider.add_span_processor(BatchSpanProcessor(OTLPSpanExporter(timeout=3)))
            trace.set_tracer_provider(provider)
        if port := os.getenv("RUNTIME_METRICS_PORT"):
            registry = CollectorRegistry()
            ProcessCollector(registry=registry)
            registry.register(RuntimeCollector(metrics))
            server, thread = start_http_server(int(port), registry=registry)
        monitor = supervise(monitor_loop(metrics), "loop-lag", metrics)
        yield
    finally:
        if monitor:
            monitor.cancel()
            await asyncio.gather(monitor, return_exceptions=True)
        if server:
            await asyncio.to_thread(server.shutdown)
            server.server_close()
            thread.join()
        if provider:
            await asyncio.to_thread(provider.shutdown)
