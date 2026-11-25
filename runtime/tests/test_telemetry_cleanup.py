"""Regression coverage for registry snapshots and pipeline telemetry."""

import asyncio

from runtime.frames.base import Frame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.telemetry.metrics import HistogramSnapshot, MetricRegistry
from runtime.telemetry.tracing import SpanRecord, Tracer


class PassProcessor(Processor):
    """Return the incoming frame unchanged."""

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        return (frame,)


class FailingProcessor(Processor):
    """Raise to exercise failed-stage instrumentation."""

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        raise ValueError("expected acceptance failure")


def test_metric_registry_snapshot_is_sorted_and_immutable() -> None:
    registry = MetricRegistry()
    registry.counter("z_counter", {"agent": "agent-a"}).increment(2)
    registry.gauge("a_gauge").set(3)
    histogram = registry.histogram("m_histogram", buckets=(0.1, 0.5))
    histogram.observe(0.05)
    histogram.observe(0.4)

    samples = registry.snapshot()

    assert [sample.name for sample in samples] == [
        "a_gauge",
        "m_histogram",
        "z_counter",
    ]
    assert samples[0].value == 3
    snapshot = samples[1].value
    assert isinstance(snapshot, HistogramSnapshot)
    assert snapshot.count == 2
    assert snapshot.total == 0.45
    assert snapshot.buckets == ((0.1, 1), (0.5, 2), (None, 2))


def test_pipeline_records_stage_duration_outcome_and_trace() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        spans: list[SpanRecord] = []
        tracer = Tracer(on_span_end=spans.append)
        pipeline = Pipeline(
            (PassProcessor(),),
            metrics=metrics,
            tracer=tracer,
        )
        context = PipelineContext(session_id="call-telemetry", agent_id="agent-a")
        frame = TextFrame(
            session_id="call-telemetry",
            sequence=1,
            text="hello",
            is_final=True,
            role="user",
        )

        result = await pipeline.process(frame, context)
        assert result == (frame,)
        assert len(spans) == 1
        assert spans[0].name == "runtime.processor"
        assert spans[0].status == "ok"

        samples = metrics.snapshot()
        operation = next(
            sample for sample in samples
            if sample.name == "runtime_processor_operations_total"
        )
        assert operation.value == 1
        assert operation.labels == (
            ("outcome", "success"),
            ("processor", "PassProcessor"),
        )
        duration = next(
            sample for sample in samples
            if sample.name == "runtime_processor_duration_seconds"
        )
        assert isinstance(duration.value, HistogramSnapshot)
        assert duration.value.count == 1
        await pipeline.close()

    asyncio.run(scenario())


def test_pipeline_records_failed_stage_and_error_span() -> None:
    async def scenario() -> None:
        metrics = MetricRegistry()
        spans: list[SpanRecord] = []
        pipeline = Pipeline(
            (FailingProcessor(),),
            metrics=metrics,
            tracer=Tracer(on_span_end=spans.append),
        )
        frame = TextFrame(
            session_id="call-failed",
            sequence=1,
            text="fail",
            is_final=True,
            role="user",
        )

        try:
            await pipeline.process(
                frame,
                PipelineContext(session_id="call-failed", agent_id="agent-a"),
            )
        except ValueError as error:
            assert str(error) == "expected acceptance failure"
        else:
            raise AssertionError("failing processor did not raise")

        operation = next(
            sample for sample in metrics.snapshot()
            if sample.name == "runtime_processor_operations_total"
        )
        assert operation.value == 1
        assert ("outcome", "error") in operation.labels
        assert spans[0].status == "error"
        await pipeline.close()

    asyncio.run(scenario())
