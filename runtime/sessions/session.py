from __future__ import annotations

import asyncio
from collections.abc import Callable

from ..frames.base import Frame
from ..pipeline.context import PipelineContext
from ..pipeline.pipeline import Pipeline
from ..pipeline.worker import PipelineWorker
from .lifecycle import SessionLifecycle
from .model import SessionState


class RuntimeSession:
    """Own one call's pipeline context and ordered execution lifecycle."""

    def __init__(
        self,
        session_id: str,
        agent_id: str,
        pipeline: Pipeline,
    ) -> None:
        if not session_id or not agent_id:
            raise ValueError("session_id and agent_id must not be empty")
        self.session_id = session_id
        self.agent_id = agent_id
        self.context = PipelineContext(session_id=session_id, agent_id=agent_id)
        self._lifecycle = SessionLifecycle()
        self._worker = PipelineWorker(pipeline, self.context)
        self._last_sequence = -1
        self._closing: asyncio.Task[None] | None = None

    @property
    def state(self) -> SessionState:
        """Return the current session lifecycle state."""
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        """Return the recorded session failure, if any."""
        return self._lifecycle.failure

    @property
    def last_sequence(self) -> int:
        """Return the last admitted frame sequence."""
        return self._last_sequence

    def start(self) -> None:
        """Enable session frame admission."""
        self._lifecycle.start()

    async def process_next(self, build_frame: Callable[[int], Frame]) -> tuple[Frame, ...]:
        """Build and reserve a sequence without yielding to another producer."""
        sequence = self._last_sequence + 1
        frame = build_frame(sequence)
        if frame.session_id != self.session_id or frame.sequence != sequence:
            raise ValueError("frame builder returned an invalid session or sequence")
        return await self.process(frame)

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        """Backpressure producers directly. Only one pipeline task runs per call."""
        if self.state is not SessionState.ACTIVE:
            raise RuntimeError(f"session is not active: {self.state.value}")
        if frame.session_id != self.session_id:
            raise ValueError("frame belongs to a different session")
        if frame.sequence < 0:
            raise ValueError("frame sequence must not be negative")
        if frame.sequence <= self._last_sequence:
            raise ValueError("frame sequence must increase monotonically")
        self._last_sequence = frame.sequence

        return await self._worker.process(frame)

    async def close(self) -> None:
        """Wait for cancellation cleanup before releasing processor state."""
        if self._closing is None:
            if self.state is SessionState.CREATED:
                self._lifecycle.close()
                return
            if self.state is SessionState.CLOSED:
                return
            self._lifecycle.begin_close()
            self._worker.stop()
            self._closing = asyncio.create_task(
                self._finish_close(), name=f"close-{self.session_id}"
            )
        await asyncio.shield(self._closing)

    async def _finish_close(self) -> None:
        try:
            await self._worker.close()
        finally:
            self.context.tool_keys.clear()
            self.context.history.clear()
            self._lifecycle.close()
