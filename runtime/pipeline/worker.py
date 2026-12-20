"""Bounded, producer-driven frame scheduling for a single call."""

from __future__ import annotations

import asyncio
import contextvars
from collections import deque
from contextlib import ExitStack
from time import monotonic

from opentelemetry import context as otel_context
from opentelemetry import trace

from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from .context import PipelineContext
from .pipeline import Pipeline


class PipelineWorker:
    """Each producer keeps its own frame and waits for its turn and result."""

    MAX_PENDING = 64
    MAX_INTERRUPTS = 4

    def __init__(self, pipeline: Pipeline, context: PipelineContext) -> None:
        self.context = context
        self._pipeline = pipeline
        self._parent = trace.get_current_span().get_span_context()
        self._turn: contextvars.Context | None = None
        self._spans = ExitStack()
        self._normal: deque[asyncio.Event] = deque()
        self._interrupts: deque[asyncio.Event] = deque()
        self._active: asyncio.Task[tuple[Frame, ...]] | None = None
        self._interrupting = False
        self._responding = False
        self._idle = asyncio.Event()
        self._idle.set()
        self._closed = False

    def _cancel_active(self) -> None:
        # A second cancel can interrupt a provider's asynchronous finally block.
        if self._active is not None and not self._active.cancelling():
            self._active.cancel()
        if self.context.playback:
            self.context.playback.discard()

    def _advance(self) -> None:
        if self._active is not None:
            return
        waiting = self._interrupts or self._normal
        if not waiting:
            self._idle.set()
        elif not self._closed:
            waiting[0].set()

    async def _wait(self, interrupt: bool) -> None:
        queue = self._interrupts if interrupt else self._normal
        limit = self.MAX_INTERRUPTS if interrupt else self.MAX_PENDING
        metrics = self.context.metrics
        if metrics:
            metrics.counter(
                "runtime_pipeline_backpressure_total",
                {"lane": "interrupt" if interrupt else "normal"},
            ).increment()
        if len(queue) >= limit:
            if metrics:
                metrics.counter("runtime_pipeline_overflow_total").increment()
            raise BufferError("session pipeline queue full")

        started = monotonic()
        lane = {"lane": "interrupt" if interrupt else "normal"}
        if metrics:
            metrics.gauge("runtime_pipeline_waiters", lane).add(1)
            metrics.histogram("runtime_pipeline_queue_fill_ratio", lane).observe(
                (len(queue) + 1) / limit
            )
        ready = asyncio.Event()
        queue.append(ready)
        if interrupt and not self._interrupting:
            self._cancel_active()
        try:
            # A control may arrive between a wake-up and resuming the producer.
            while not self._closed:
                if self._active is None and (self._interrupts or self._normal)[0] is ready:
                    queue.popleft()
                    return
                ready.clear()
                await ready.wait()
            raise asyncio.CancelledError
        except BaseException:
            queue.remove(ready)
            self._advance()
            raise
        finally:
            if metrics:
                metrics.gauge("runtime_pipeline_waiters", lane).add(-1)
                metrics.histogram("runtime_pipeline_queue_wait_seconds", lane).observe(
                    monotonic() - started
                )

    def _end_turn(self, error: BaseException | None = None) -> None:
        if self._turn is not None:
            turn, self._turn = self._turn, None
            if error is None:
                turn.run(self._spans.close)
            else:
                turn.run(self._spans.__exit__, type(error), error, error.__traceback__)

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        if self._closed:
            raise asyncio.CancelledError
        # End markers must stay behind the audio they finalize.
        interrupt = isinstance(frame, ControlFrame) and frame.action == "user_turn_started"
        ending = isinstance(frame, ControlFrame) and frame.action == "user_turn_ended"
        interrupted = (
            interrupt
            and not self._interrupting
            and (
                (self._responding and self._active is not None and not self._active.done())
                or bool(self.context.playback and self.context.playback.pending)
            )
        )
        started = monotonic()
        if self._active is not None or self._interrupts or self._normal:
            await self._wait(interrupt)

        self._idle.clear()
        self._interrupting = interrupt
        self._responding = ending or isinstance(frame, TextFrame)
        try:
            token = None
            if self._parent.is_valid:
                parent = trace.set_span_in_context(trace.NonRecordingSpan(self._parent))
                token = otel_context.attach(parent)
            try:
                if interrupt or (ending and self._turn is None):
                    self._end_turn()
                    # Enter and exit the span in one context, even when different
                    # producers submit the onset, speech frames and endpoint.
                    self._turn = contextvars.copy_context()
                    self._turn.run(
                        self._spans.enter_context, self._pipeline.turn_span(frame.sequence)
                    )
                self._active = asyncio.create_task(
                    self._pipeline.process(frame, self.context),
                    name=f"pipeline-{self.context.session_id}",
                    context=self._turn.copy() if self._turn is not None else None,
                )
            finally:
                if token is not None:
                    otel_context.detach(token)
            # A producer may be cancelled while an interruption is already
            # unwinding the provider. Forward cancellation only once and keep
            # the slot until the provider has actually finished cleanup.
            try:
                result = await asyncio.shield(self._active)
                if interrupted and self.context.metrics:
                    self.context.metrics.counter("runtime_turn_interruptions_total").increment()
                    self.context.metrics.histogram("runtime_interruption_seconds").observe(
                        monotonic() - started
                    )
                if ending:
                    self._end_turn()
                return result
            except asyncio.CancelledError:
                self._cancel_active()
                while not self._active.done():
                    try:
                        await asyncio.wait((self._active,))
                    except asyncio.CancelledError:
                        continue
                if not self._active.cancelled():
                    self._active.exception()
                raise
        except BaseException as error:
            self._end_turn(error)
            raise
        finally:
            self._active = None
            self._responding = False
            self._interrupting = False
            self._advance()

    def stop(self) -> None:
        """Fence dispatch synchronously before yielding to cleanup."""
        self._closed = True
        self._cancel_active()
        for ready in (*self._interrupts, *self._normal):
            ready.set()

    async def close(self) -> None:
        self.stop()
        await self._idle.wait()
        self._end_turn()
        await self._pipeline.on_session_end(self.context.session_id)
