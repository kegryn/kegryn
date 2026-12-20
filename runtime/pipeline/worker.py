"""Bounded, producer-driven frame scheduling for a single call."""

from __future__ import annotations

import asyncio
from collections import deque

from opentelemetry import context as otel_context
from opentelemetry import trace

from ..frames.base import Frame
from ..frames.control import ControlFrame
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
        self._normal: deque[asyncio.Event] = deque()
        self._interrupts: deque[asyncio.Event] = deque()
        self._active: asyncio.Task[tuple[Frame, ...]] | None = None
        self._interrupting = False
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

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        if self._closed:
            raise asyncio.CancelledError
        # End markers must stay behind the audio they finalize.
        interrupt = isinstance(frame, ControlFrame) and frame.action == "user_turn_started"
        if self._active is not None or self._interrupts or self._normal:
            await self._wait(interrupt)

        self._idle.clear()
        self._interrupting = interrupt
        try:
            token = None
            if self._parent.is_valid:
                parent = trace.set_span_in_context(trace.NonRecordingSpan(self._parent))
                token = otel_context.attach(parent)
            try:
                self._active = asyncio.create_task(
                    self._pipeline.process(frame, self.context),
                    name=f"pipeline-{self.context.session_id}",
                )
            finally:
                if token is not None:
                    otel_context.detach(token)
            # A producer may be cancelled while an interruption is already
            # unwinding the provider. Forward cancellation only once and keep
            # the slot until the provider has actually finished cleanup.
            try:
                return await asyncio.shield(self._active)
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
        finally:
            self._active = None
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
        await self._pipeline.on_session_end(self.context.session_id)
