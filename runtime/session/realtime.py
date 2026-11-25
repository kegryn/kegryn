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
    """Own one call's pipeline context and ordered execution lifecycle."""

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
        self._admission_lock = asyncio.Lock()
        self._last_sequence = -1
        self._close_lock = asyncio.Lock()
        self._accepting = False
        self._process_tasks: set[asyncio.Task[object]] = set()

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
        self._accepting = True

    async def process(self, frame: Frame) -> tuple[Frame, ...]:
        """Admit a frame and await its ordered processing."""
        if frame.session_id != self.session_id:
            raise ValueError("frame belongs to a different session")
        if frame.sequence < 0:
            raise ValueError("frame sequence must not be negative")

        task = asyncio.current_task()
        if task is None:
            raise RuntimeError("session processing requires an asyncio task")
        async with self._admission_lock:
            if not self._accepting or self.state is not SessionState.ACTIVE:
                raise RuntimeError(f"session is not active: {self.state.value}")
            self._process_tasks.add(task)

        try:
            async with self._sequence_lock:
                if not self._accepting or self.state is not SessionState.ACTIVE:
                    raise RuntimeError(f"session is not active: {self.state.value}")
                if frame.sequence <= self._last_sequence:
                    raise ValueError("frame sequence must increase monotonically")
                self._last_sequence = frame.sequence

            output: list[tuple[Frame, ...]] = []

            async def execute() -> None:
                output.append(await self._pipeline.process(frame, self.context))

            interrupt = (
                isinstance(frame, ControlFrame)
                and frame.action == "user_turn_started"
            )
            await self._workers.submit(
                self.session_id,
                execute,
                interrupt=interrupt,
            )
            return output[0]
        except asyncio.CancelledError:
            raise
        except Exception as error:
            self._lifecycle.fail(error)
            raise
        finally:
            async with self._admission_lock:
                self._process_tasks.discard(task)

    async def close(self) -> None:
        """Stop admission, cancel active work, and release session resources."""
        async with self._close_lock:
            if self.state is SessionState.CLOSED:
                return
            if self.state is SessionState.CREATED:
                self._accepting = False
                self._lifecycle.close()
                return

            async with self._admission_lock:
                self._accepting = False
                tasks = tuple(
                    task
                    for task in self._process_tasks
                    if task is not asyncio.current_task() and not task.done()
                )

            if self.state is not SessionState.CLOSING:
                self._lifecycle.begin_close()

            failures: list[BaseException] = []
            try:
                await self._workers.cancel_session(self.session_id)
            except BaseException as error:
                failures.append(error)

            if tasks:
                results = await asyncio.gather(*tasks, return_exceptions=True)
                failures.extend(
                    result
                    for result in results
                    if isinstance(result, BaseException)
                    and not isinstance(result, asyncio.CancelledError)
                )

            try:
                await self._pipeline.on_session_end(self.session_id)
            except BaseException as error:
                failures.append(error)
            finally:
                try:
                    await self._workers.release_session(self.session_id)
                except BaseException as error:
                    failures.append(error)
                self._lifecycle.close()

            if failures:
                raise BaseExceptionGroup("session shutdown encountered failures", failures)
