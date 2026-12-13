"""Lightweight trace context propagation and span recording."""

from __future__ import annotations

import contextvars
import re
import time
import uuid
from collections.abc import Callable, Iterator
from contextlib import contextmanager, nullcontext
from dataclasses import dataclass
from types import TracebackType

from opentelemetry import trace

_TRACEPARENT = re.compile(r"^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$")
_current_context: contextvars.ContextVar[TraceContext | None] = contextvars.ContextVar(
    "kegryn_trace_context",
    default=None,
)


@dataclass(frozen=True, slots=True)
class TraceContext:
    trace_id: str
    span_id: str
    trace_flags: str = "01"

    def __post_init__(self) -> None:
        if not re.fullmatch(r"[0-9a-f]{32}", self.trace_id) or self.trace_id == "0" * 32:
            raise ValueError("trace_id must be a non-zero 32-character lowercase hex value")
        if not re.fullmatch(r"[0-9a-f]{16}", self.span_id) or self.span_id == "0" * 16:
            raise ValueError("span_id must be a non-zero 16-character lowercase hex value")
        if not re.fullmatch(r"[0-9a-f]{2}", self.trace_flags):
            raise ValueError("trace_flags must be a two-character lowercase hex value")

    def to_traceparent(self) -> str:
        return f"00-{self.trace_id}-{self.span_id}-{self.trace_flags}"

    @classmethod
    def from_traceparent(cls, value: str) -> TraceContext:
        match = _TRACEPARENT.fullmatch(value.strip())
        if match is None:
            raise ValueError("invalid W3C traceparent header")
        return cls(*match.groups())


@dataclass(frozen=True, slots=True)
class SpanContext:
    trace_id: str
    span_id: str
    parent_span_id: str | None


@dataclass(frozen=True, slots=True)
class SpanRecord:
    name: str
    context: SpanContext
    started_at: float
    ended_at: float
    attributes: tuple[tuple[str, str | int | float | bool], ...]
    status: str
    error_type: str | None

    @property
    def duration(self) -> float:
        return max(0.0, self.ended_at - self.started_at)


def current_trace_context() -> TraceContext | None:
    """Return the trace context active in the current async execution context."""
    return _current_context.get()


class Span:
    """A context-managed span that restores its parent context when finished."""

    def __init__(
        self,
        name: str,
        context: SpanContext,
        trace_context: TraceContext,
        attributes: dict[str, str | int | float | bool] | None = None,
        on_end: Callable[[SpanRecord], None] | None = None,
    ) -> None:
        if not name or not name.strip():
            raise ValueError("span name must not be empty")
        self.name = name
        self.context = context
        self.trace_context = trace_context
        self.attributes = dict(attributes or {})
        self._on_end = on_end
        self._started_at = time.monotonic()
        self._token: contextvars.Token[TraceContext | None] | None = None
        self._ended = False

    def __enter__(self) -> Span:
        if self._token is not None or self._ended:
            raise RuntimeError("span cannot be entered more than once")
        self._token = _current_context.set(self.trace_context)
        return self

    def __exit__(
        self,
        exc_type: type[BaseException] | None,
        exc: BaseException | None,
        traceback: TracebackType | None,
    ) -> bool:
        if self._ended:
            return False
        if self._token is not None:
            _current_context.reset(self._token)
        self._ended = True
        record = SpanRecord(
            name=self.name,
            context=self.context,
            started_at=self._started_at,
            ended_at=time.monotonic(),
            attributes=tuple(sorted(self.attributes.items())),
            status="error" if exc is not None else "ok",
            error_type=type(exc).__name__ if exc is not None else None,
        )
        if self._on_end is not None:
            self._on_end(record)
        return False


class Tracer:
    """Creates spans and optionally sends completed records to a callback."""

    def __init__(self, on_span_end: Callable[[SpanRecord], None] | None = None) -> None:
        self._on_span_end = on_span_end

    def start_span(
        self,
        name: str,
        attributes: dict[str, str | int | float | bool] | None = None,
    ) -> Span:
        parent = current_trace_context()
        trace_id = parent.trace_id if parent is not None else uuid.uuid4().hex
        span_id = uuid.uuid4().hex[:16]
        context = SpanContext(
            trace_id=trace_id,
            span_id=span_id,
            parent_span_id=parent.span_id if parent is not None else None,
        )
        trace_context = TraceContext(trace_id, span_id, parent.trace_flags if parent else "01")
        return Span(name, context, trace_context, attributes, self._on_span_end)

    @staticmethod
    def inject(context: TraceContext | None = None) -> dict[str, str]:
        active = context or current_trace_context()
        return {"traceparent": active.to_traceparent()} if active is not None else {}

    @staticmethod
    def extract(headers: dict[str, str]) -> TraceContext | None:
        value = next(
            (item for key, item in headers.items() if key.lower() == "traceparent"),
            None,
        )
        if value is None:
            return None
        return TraceContext.from_traceparent(value)


@contextmanager
def operation(
    name, *, kind=trace.SpanKind.INTERNAL, context=None, attributes=None
) -> Iterator[trace.Span]:
    # Exception messages can contain provider responses or unredacted speech.
    with trace.get_tracer("kegryn.runtime").start_as_current_span(
        name,
        kind=kind,
        context=context,
        attributes=attributes,
        record_exception=False,
        set_status_on_exception=False,
    ) as span:
        try:
            yield span
        except BaseException:
            span.set_status(trace.StatusCode.ERROR)
            raise


class PipelineTracer:
    def start_span(self, name: str, attributes: dict[str, str]):
        # Keep packet-rate observations in histograms. Trace higher-level pipeline work.
        if attributes.get("frame_type") in {"Frame", "AudioFrame"}:
            return nullcontext()
        return operation(name, attributes=attributes)
