from __future__ import annotations

import asyncio

from opentelemetry import context as otel_context
from opentelemetry import trace

from ..frames.base import Frame
from ..frames.control import ControlFrame
from .context import PipelineContext
from .pipeline import Pipeline


class PipelineWorker:
    """Serialize ordinary frames and allow confirmed interruptions to cancel in-flight work."""

    def __init__(self, pipeline: Pipeline, context: PipelineContext) -> None:
        self.context = context
        self._closed = False
        # Media may arrive on a task unrelated to the admission RPC. Retain only
        # its span identity, never request metadata or the recording span.
        self._parent = trace.get_current_span().get_span_context()
        self._pipeline = pipeline
        # Only the head of the FIFO competes with interruptions for execution.
        self._normal = asyncio.Lock()
        self._execution = asyncio.Lock()
        self._active: asyncio.Task[tuple[Frame, ...]] | None = None

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            if self._active is not None:
                self._active.cancel()
            return await self._execute(frame)
        async with self._normal:
            return await self._execute(frame)

    async def _execute(self, frame: Frame) -> tuple[Frame, ...]:
        async with self._execution:
            if self._closed:
                raise asyncio.CancelledError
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
            try:
                return await self._active
            finally:
                self._active = None

    async def close(self) -> None:
        self._closed = True
        if self._active is not None:
            self._active.cancel()
        async with self._execution:
            await self._pipeline.on_session_end(self.context.session_id)
