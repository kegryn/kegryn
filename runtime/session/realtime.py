"""Realtime session coordinating ordered frame processing and cancellation."""

from __future__ import annotations

import asyncio

from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.worker.pool import WorkerPool

from .lifecycle import SessionLifecycle, SessionState


class RealtimeSession:
    """Owns one call's pipeline context and ordered execution lifecycle."""

    def __init__(
        self,
        session_id: str,
        agent_id: str,
        pipeline: Pipeline,
        workers: WorkerPool,
    ) -> None:
        if not session_id or not agent_id:
            raise ValueError("session_id and agent_id must not be empty")
        self.session_id = session_id
        self.agent_id = agent_id
        self.context = PipelineContext(session_id=session_id, agent_id=agent_id)
        self._pipeline = pipeline
        self._workers = workers
        self._lifecycle = SessionLifecycle()
        self._sequence_lock = asyncio.Lock()
        self._last_sequence = -1
        self._close_lock = asyncio.Lock()

    @property
    def state(self) -> SessionState:
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        return self._lifecycle.failure

    @property
    def last_sequence(self) -> int:
        return self._last_sequence

    def start(self) -> None:
        self._lifecycle.start()

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        """Submit frames in sequence order and let interruption preempt generation."""
        if frame.session_id != self.session_id:
            raise ValueError("frame belongs to a different session")
        if frame.sequence < 0:
            raise ValueError("frame sequence must not be negative")
        if self.state is not SessionState.ACTIVE:
            raise RuntimeError(f"session is not active: {self.state.value}")

        async with self._sequence_lock:
            if self.state is not SessionState.ACTIVE:
                raise RuntimeError(f"session is not active: {self.state.value}")
            if frame.sequence <= self._last_sequence:
                raise ValueError("frame sequence must increase monotonically")
            self._last_sequence = frame.sequence

        output: list[tuple[Frame, ...]] = []

        async def execute() -> None:
            output.append(await self._pipeline.process(frame, self.context))

        interrupt = isinstance(frame, ControlFrame) and frame.action == "user_turn_started"
        try:
            await self._workers.submit(self.session_id, execute, interrupt=interrupt)
        except asyncio.CancelledError:
            raise
        except Exception as error:
            self._lifecycle.fail(error)
            raise
        return output[0]

    async def close(self) -> None:
        """Cancel session work, release processor state, and transition to closed."""
        async with self._close_lock:
            if self.state is SessionState.CLOSED:
                return
            if self.state is SessionState.CREATED:
                self._lifecycle.close()
                return
            self._lifecycle.begin_close()
            try:
                await self._workers.cancel_session(self.session_id)
            finally:
                try:
                    await self._pipeline.on_session_end(self.session_id)
                finally:
                    await self._workers.release_session(self.session_id)
                    self._lifecycle.close()
