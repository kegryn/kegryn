"""Top-level lifecycle coordinator for real-time agents, sessions, workers, and telemetry."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from time import monotonic

from .agents.agent import Agent
from .agents.execution import AgentExecution, AgentSessionContext
from .audio.ingress import AudioIngress
from .audio.input import AudioInput
from .audio.output import AudioOutput
from .frames.base import Frame
from .frames.control import ControlFrame
from .session.factory import SessionFactory
from .session.realtime import RealtimeSession
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import Tracer
from .turns.coordinator import TurnCoordinator
from .worker.pool import WorkerPool


@dataclass(slots=True)
class _AgentRuntime:
    """Resources owned by one registered agent."""

    agent: Agent
    execution: AgentExecution
    sessions: SessionFactory


class Runtime:
    """Own process lifecycle and coordinate real-time agent execution."""

    def __init__(
        self,
        workers: WorkerPool,
        *,
        metrics: MetricRegistry | None = None,
        tracer: Tracer | None = None,
    ) -> None:
        self._workers = workers
        self.metrics = metrics or MetricRegistry()
        self.tracer = tracer or Tracer()
        self._agents: dict[str, _AgentRuntime] = {}
        self._sessions: dict[str, RealtimeSession] = {}
        self._session_owners: dict[str, _AgentRuntime] = {}
        self._session_contexts: dict[str, AgentSessionContext] = {}
        self._lock = asyncio.Lock()
        self._started = False
        self._closing = False
        self._closed = False
        self._shutdown_task: asyncio.Task[None] | None = None
        self._audio_ingress: AudioIngress | None = None
        self._audio_tasks: set[asyncio.Task[None]] = set()
        self._inflight_processes: set[asyncio.Task[object]] = set()
        self._process_idle = asyncio.Event()
        self._process_idle.set()
        self._active_sessions = self.metrics.gauge("runtime_sessions_active")
        self._process_duration = self.metrics.histogram("runtime_frame_processing_seconds")
        self._session_created = self.metrics.counter("runtime_sessions_created_total")
        self._session_closed = self.metrics.counter("runtime_sessions_closed_total")

    @property
    def started(self) -> bool:
        """Whether the runtime has completed startup and is accepting work."""
        return self._started and not self._closing and not self._closed

    def attach_audio_input(self, audio_input: AudioInput) -> None:
        """Attach one bounded audio ingress before runtime startup."""
        if self._started or self._closing or self._closed:
            raise RuntimeError("audio ingress must be attached before runtime startup")
        if self._audio_ingress is not None:
            raise ValueError("audio ingress is already attached")
        turn_coordinator = TurnCoordinator(
            self.metrics,
            process_next_frame=self.process_next,
            interrupt_session=self.interrupt_session,
        )
        self._audio_ingress = AudioIngress(
            audio_input,
            self.metrics,
            session_active=self._audio_session_active,
            process_next_frame=self.process_next,
            turn_coordinator=turn_coordinator,
        )

    async def register_agent(self, agent: Agent, execution: AgentExecution) -> None:
        """Register a real-time agent execution implementation before startup."""
        async with self._lock:
            if self._started or self._closing or self._closed:
                raise RuntimeError("agents can only be registered before runtime startup")
            if agent.agent_id in self._agents:
                raise ValueError(f"agent {agent.agent_id!r} is already registered")
            self._agents[agent.agent_id] = _AgentRuntime(
                agent=agent,
                execution=execution,
                sessions=SessionFactory(execution, self._workers),
            )

    async def start(self) -> None:
        """Start workers and agents atomically, rolling back partial startup."""
        async with self._lock:
            if self._closing or self._closed:
                raise RuntimeError("runtime is closed")
            if self._started:
                raise RuntimeError("runtime is already started")
            if not self._agents:
                raise RuntimeError("at least one agent must be registered")

            await self._workers.start()
            started: list[Agent] = []
            try:
                for item in self._agents.values():
                    item.agent.start()
                    started.append(item.agent)
            except Exception:
                for agent in reversed(started):
                    agent.stop()
                await self._workers.stop()
                raise
            self._started = True
            if self._audio_ingress is not None:
                task = asyncio.create_task(
                    self._audio_ingress.run(),
                    name="kegryn-runtime-audio-ingress",
                )
                self._audio_tasks.add(task)
                task.add_done_callback(self._audio_tasks.discard)

    async def create_session(self, session_id: str, agent_id: str) -> RealtimeSession:
        """Open an isolated agent conversation for a new live session."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting sessions")
            if session_id in self._sessions:
                raise ValueError(f"session {session_id!r} is already active")
            item = self._agents.get(agent_id)
            if item is None:
                raise KeyError(f"unknown agent {agent_id!r}")
            if item.agent.state.value != "running":
                raise RuntimeError(f"agent {agent_id!r} is not running")

            context = AgentSessionContext(
                session_id=session_id,
                config=item.agent.config,
                metrics=self.metrics,
                tracer=self.tracer,
                metadata={},
            )
            session = await item.sessions.create(context)
            self._sessions[session_id] = session
            self._session_owners[session_id] = item
            self._session_contexts[session_id] = context
            self._active_sessions.add(1)
            self._session_created.increment()
            return session

    async def set_audio_output(
        self,
        session_id: str,
        output: AudioOutput,
        *,
        flush: Callable[[str], Awaitable[None]] | None = None,
    ) -> None:
        """Bind an async audio sink and optional barge-in flush to a session."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting output configuration")
            context = self._session_contexts.get(session_id)
            if context is None:
                raise KeyError(f"unknown session {session_id!r}")
            context.metadata["audio_output"] = output
            if flush is not None:
                context.metadata["audio_output_flush"] = flush
            else:
                context.metadata.pop("audio_output_flush", None)

    async def interrupt_session(
        self,
        session_id: str,
        *,
        reason: str = "user_speech",
    ) -> tuple[Frame, ...]:
        """Interrupt current work and flush assistant output for a session."""
        return await self.process_next(
            session_id,
            lambda sequence: ControlFrame(
                session_id=session_id,
                sequence=sequence,
                action="user_turn_started",
                reason=reason,
            ),
        )

    async def process_next(
        self,
        session_id: str,
        build_frame: Callable[[int], Frame],
    ) -> tuple[Frame, ...]:
        """Reserve and admit the next session event through its shared allocator."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting work")
            session = self._sessions.get(session_id)
            if session is None:
                raise KeyError(f"unknown session {session_id!r}")
            task = asyncio.current_task()
            if task is None:
                raise RuntimeError("runtime processing requires an asyncio task")
            self._inflight_processes.add(task)
            self._process_idle.clear()

        started_at = monotonic()
        frame_type_name = "Frame"

        def build_sequenced_frame(sequence: int) -> Frame:
            nonlocal frame_type_name
            frame = build_frame(sequence)
            frame_type_name = type(frame).__name__
            return frame

        try:
            with self.tracer.start_span("runtime.session.process", {"frame_type": "Frame"}):
                result = await session.process_next(build_sequenced_frame)
            if self._closing or self._closed:
                raise RuntimeError("runtime is shutting down")
            self.metrics.counter(
                "runtime_frames_processed_total",
                {"frame_type": frame_type_name},
            ).increment()
            return result
        except asyncio.CancelledError:
            self.metrics.counter(
                "runtime_frames_cancelled_total",
                {"frame_type": frame_type_name},
            ).increment()
            raise
        except Exception:
            self.metrics.counter(
                "runtime_frames_failed_total",
                {"frame_type": frame_type_name},
            ).increment()
            raise
        finally:
            self._process_duration.observe(monotonic() - started_at)
            async with self._lock:
                task = asyncio.current_task()
                if task is not None:
                    self._inflight_processes.discard(task)
                if not self._inflight_processes:
                    self._process_idle.set()

    async def process(self, session_id: str, frame: Frame) -> tuple[Frame, ...]:
        """Admit one explicitly sequenced event while the runtime is active."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting work")
            session = self._sessions.get(session_id)
            if session is None:
                raise KeyError(f"unknown session {session_id!r}")
            task = asyncio.current_task()
            if task is None:
                raise RuntimeError("runtime processing requires an asyncio task")
            self._inflight_processes.add(task)
            self._process_idle.clear()

        started_at = monotonic()
        frame_type = type(frame).__name__
        try:
            with self.tracer.start_span(
                "runtime.session.process", {"frame_type": frame_type}
            ):
                result = await session.process(frame)
            if self._closing or self._closed:
                raise RuntimeError("runtime is shutting down")
            self.metrics.counter(
                "runtime_frames_processed_total",
                {"frame_type": frame_type},
            ).increment()
            return result
        except asyncio.CancelledError:
            self.metrics.counter(
                "runtime_frames_cancelled_total",
                {"frame_type": frame_type},
            ).increment()
            raise
        except Exception:
            self.metrics.counter(
                "runtime_frames_failed_total",
                {"frame_type": frame_type},
            ).increment()
            raise
        finally:
            self._process_duration.observe(monotonic() - started_at)
            async with self._lock:
                task = asyncio.current_task()
                if task is not None:
                    self._inflight_processes.discard(task)
                if not self._inflight_processes:
                    self._process_idle.set()

    async def close_session(self, session_id: str) -> None:
        """Remove session admission before cancelling and releasing its resources."""
        async with self._lock:
            session = self._sessions.pop(session_id, None)
            owner = self._session_owners.pop(session_id, None)
            self._session_contexts.pop(session_id, None)
            if session is not None and owner is not None:
                self._active_sessions.add(-1)
                self._session_closed.increment()
        if session is None or owner is None:
            return

        try:
            await owner.sessions.close(session_id)
        finally:
            if self._audio_ingress is not None:
                await self._audio_ingress.remove_session(session_id)

    async def _audio_session_active(self, session_id: str) -> bool:
        """Check audio admission under the runtime lifecycle lock."""
        async with self._lock:
            return self.started and session_id in self._sessions

    async def close(self) -> None:
        """Start one shielded shutdown operation shared by all close callers."""
        async with self._lock:
            if self._shutdown_task is None:
                self._closing = True
                self._started = False
                self._shutdown_task = asyncio.create_task(
                    self._shutdown(), name="kegryn-runtime-shutdown"
                )
            shutdown_task = self._shutdown_task
        await asyncio.shield(shutdown_task)

    async def _shutdown(self) -> None:
        """Attempt every cleanup in dependency order and aggregate failures."""
        agents = tuple(self._agents.values())
        failures: list[BaseException] = []

        for task in tuple(self._audio_tasks):
            task.cancel()
        if self._audio_tasks:
            results = await asyncio.gather(*self._audio_tasks, return_exceptions=True)
            failures.extend(
                result
                for result in results
                if isinstance(result, BaseException)
                and not isinstance(result, asyncio.CancelledError)
            )
        self._audio_tasks.clear()

        if self._audio_ingress is not None:
            try:
                await self._audio_ingress.stop_accepting()
            except BaseException as error:
                failures.append(error)

        for item in agents:
            try:
                await item.sessions.close_all()
            except BaseException as error:
                failures.append(error)

        await self._process_idle.wait()

        if self._audio_ingress is not None:
            try:
                await self._audio_ingress.close()
            except BaseException as error:
                failures.append(error)

        async with self._lock:
            self._sessions.clear()
            self._session_owners.clear()
            self._session_contexts.clear()
            self._active_sessions.set(0)

        for item in agents:
            try:
                await item.execution.close()
            except BaseException as error:
                failures.append(error)
            try:
                item.agent.stop()
            except BaseException as error:
                failures.append(error)

        try:
            await self._workers.stop()
        except BaseException as error:
            failures.append(error)

        self._closed = True
        if failures:
            raise BaseExceptionGroup("runtime shutdown encountered failures", failures)

    async def __aenter__(self) -> Runtime:
        await self.start()
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.close()
