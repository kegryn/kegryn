"""Lifecycle state and transitions for runtime sessions."""

from __future__ import annotations

import asyncio
from collections.abc import Callable
from enum import Enum

from opentelemetry import context as otel_context
from opentelemetry import trace

from .pipeline.contracts import ControlFrame, Frame, PipelineContext
from .pipeline.voice import Pipeline


class SessionState(Enum):
    """States supported by a runtime session."""

    CREATED = "created"
    ACTIVE = "active"
    CLOSING = "closing"
    CLOSED = "closed"
    FAILED = "failed"


class SessionLifecycle:
    """Enforces explicit session lifecycle transitions."""

    def __init__(self) -> None:
        self._state = SessionState.CREATED
        self._failure: str | None = None

    @property
    def state(self) -> SessionState:
        return self._state

    @property
    def failure(self) -> str | None:
        return self._failure

    def start(self) -> None:
        if self._state is not SessionState.CREATED:
            raise RuntimeError(f"cannot start a session in state {self._state.value}")
        self._state = SessionState.ACTIVE

    def begin_close(self) -> None:
        if self._state not in (SessionState.ACTIVE, SessionState.FAILED):
            raise RuntimeError(f"cannot close a session in state {self._state.value}")
        self._state = SessionState.CLOSING

    def close(self) -> None:
        if self._state not in (SessionState.CREATED, SessionState.CLOSING):
            raise RuntimeError(f"cannot finish closing a session in state {self._state.value}")
        self._state = SessionState.CLOSED

    def fail(self, error: BaseException) -> None:
        if self._state in (SessionState.CLOSED, SessionState.FAILED):
            return
        self._failure = f"{type(error).__name__}: {error}"
        self._state = SessionState.FAILED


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
        # Media may arrive on a task unrelated to the admission RPC. Retain only
        # its span identity, never request metadata or the recording span.
        self._parent = trace.get_current_span().get_span_context()
        self._pipeline = pipeline
        self._lifecycle = SessionLifecycle()
        # Only the head of the FIFO competes with interruptions for execution.
        self._normal = asyncio.Lock()
        self._execution = asyncio.Lock()
        self._active: asyncio.Task[tuple[Frame, ...]] | None = None
        self._last_sequence = -1
        self._close_task: asyncio.Task[None] | None = None
        self._interrupting = False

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

        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            if (
                self._active is not None
                and not self._interrupting
                and not self._active.cancelling()
            ):
                self._active.cancel()
            return await self._execute(frame, interrupt=True)
        async with self._normal:
            return await self._execute(frame)

    async def _execute(self, frame: Frame, *, interrupt: bool = False) -> tuple[Frame, ...]:
        async with self._execution:
            if self.state is not SessionState.ACTIVE:
                raise asyncio.CancelledError
            token = None
            if self._parent.is_valid:
                parent = trace.set_span_in_context(trace.NonRecordingSpan(self._parent))
                token = otel_context.attach(parent)
            try:
                self._active = asyncio.create_task(
                    self._pipeline.process(frame, self.context), name=f"pipeline-{self.session_id}"
                )
            finally:
                if token is not None:
                    otel_context.detach(token)
            self._interrupting = interrupt
            try:
                return await self._active
            finally:
                self._active = None
                self._interrupting = False

    async def close(self) -> None:
        """Share one cleanup task, even when a close caller is cancelled."""
        if self._close_task is None:
            if self.state is SessionState.CLOSED:
                return
            if self.state is SessionState.CREATED:
                self._lifecycle.close()
                return
            self._lifecycle.begin_close()
            self._close_task = asyncio.create_task(
                self._close(), name=f"session-close-{self.session_id}"
            )
        await asyncio.shield(self._close_task)

    async def _close(self) -> None:
        if self._active is not None and not self._active.cancelling():
            self._active.cancel()
        async with self._execution:
            try:
                await self._pipeline.on_session_end(self.session_id)
            finally:
                self.context.history.clear()
                self.context.metadata.clear()
                self._lifecycle.close()
