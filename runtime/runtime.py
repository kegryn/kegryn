"""Top-level lifecycle coordinator for agents, sessions, and telemetry."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable, Iterator
from contextlib import contextmanager
from dataclasses import dataclass
from time import monotonic

from .agent import Agent, AgentState
from .audio.streaming import AudioIngress, AudioInput
from .pipeline.contracts import AudioOutput, ControlFrame, Frame
from .pipeline.voice import Pipeline
from .session import RuntimeSession
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import PipelineTracer, Tracer


@dataclass(slots=True)
class _AgentRuntime:
    """Resources owned by one registered agent."""

    agent: Agent
    pipeline: Pipeline


class Runtime:
    """Own process lifecycle and coordinate admission, sessions, and shutdown."""

    def __init__(
        self,
        *,
        metrics: MetricRegistry | None = None,
        tracer: Tracer | PipelineTracer | None = None,
    ) -> None:
        self.metrics = metrics or MetricRegistry()
        self.tracer = tracer or Tracer()
        self._agents: dict[str, _AgentRuntime] = {}
        self._session_agents: dict[str, _AgentRuntime] = {}
        self._closing_sessions: dict[str, asyncio.Task[None]] = {}
        self._sessions: dict[str, RuntimeSession] = {}

        self._lock = asyncio.Lock()
        self._started = False
        self._closing = False
        self._closed = False
        self._shutdown_task: asyncio.Task[None] | None = None
        self._audio_ingress: AudioIngress | None = None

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
        self._audio_ingress = AudioIngress(
            audio_input,
            self.metrics,
            session_active=self._audio_session_active,
            process_next_frame=self.process_next,
            interrupt_session=self.interrupt_session,
        )

    async def register_agent(self, agent: Agent, pipeline: Pipeline) -> None:
        """Register an agent and its isolated processor graph before startup."""
        async with self._lock:
            if self._started or self._closing or self._closed:
                raise RuntimeError("agents can only be registered before runtime startup")
            self._register(agent, pipeline)

    def has_agent(self, agent_id: str) -> bool:
        return agent_id in self._agents

    async def load_agent(self, agent: Agent, pipeline: Pipeline) -> None:
        """Register a shared local agent while the runtime is running."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting agents")
            self._register(agent, pipeline)

    def _register(self, agent: Agent, pipeline: Pipeline) -> None:
        if agent.agent_id in self._agents:
            raise ValueError(f"agent {agent.agent_id!r} is already registered")
        self._require_unowned(agent, pipeline)
        pipeline.configure_telemetry(self.metrics, self.tracer)
        if self.started:
            agent.start()
        self._agents[agent.agent_id] = _AgentRuntime(
            agent=agent,
            pipeline=pipeline,
        )

    def _require_unowned(self, agent: Agent, pipeline: Pipeline) -> None:
        if agent.state is not AgentState.CREATED:
            raise ValueError("agent must be newly created")
        for resources in (self._agents, self._session_agents):
            for item in resources.values():
                if item.agent is agent or item.pipeline is pipeline:
                    raise ValueError("agent or pipeline is already owned by the runtime")

    async def start(self) -> None:
        """Start agents atomically, rolling back partial startup."""
        async with self._lock:
            if self._closing or self._closed:
                raise RuntimeError("runtime is closed")
            if self._started:
                raise RuntimeError("runtime is already started")

            if any(item.agent.state is not AgentState.CREATED for item in self._agents.values()):
                raise RuntimeError("registered agents must be newly created")

            started: list[Agent] = []
            try:
                for item in self._agents.values():
                    item.agent.start()
                    started.append(item.agent)
            except Exception:
                for agent in reversed(started):
                    agent.stop()
                raise
            self._started = True

    async def create_session(
        self, session_id: str, agent_id: str, *, composed: tuple[Agent, Pipeline] | None = None
    ) -> RuntimeSession:
        """Take ownership of a call-specific pipeline on successful admission."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting sessions")
            if not session_id or not agent_id:
                raise ValueError("session_id and agent_id must not be empty")
            if session_id in self._sessions or session_id in self._closing_sessions:
                raise ValueError(f"session {session_id!r} is already active")
            if composed is not None:
                agent, pipeline = composed
                if agent.agent_id != agent_id:
                    raise ValueError("agent identity mismatch")
                self._require_unowned(agent, pipeline)
                pipeline.configure_telemetry(self.metrics, self.tracer)
                item = _AgentRuntime(agent, pipeline)
            else:
                item = self._agents.get(agent_id)
            if item is None:
                raise KeyError(f"unknown agent {agent_id!r}")
            if composed is None and item.agent.state is not AgentState.RUNNING:
                raise RuntimeError(f"agent {agent_id!r} is not running")

            session = RuntimeSession(session_id, agent_id, item.pipeline)
            session.start()
            session.context.metadata["agent_instructions"] = item.agent.config.instructions
            session.context.metadata["agent_tools"] = item.agent.config.tools
            session.context.metrics = self.metrics
            # Until admission commits, the caller still owns the composed pipeline.
            if composed is not None:
                item.agent.start()
            try:
                if self._audio_ingress:
                    self._audio_ingress.add_session(session_id)
            except BaseException:
                if composed is not None:
                    item.agent.stop()
                raise
            if composed is not None:
                self._session_agents[session_id] = item
            self._sessions[session_id] = session
            self._active_sessions.add(1)
            self._session_created.increment()
            return session

    async def set_audio_output(
        self,
        session_id: str,
        output: AudioOutput,
        *,
        flush: Callable[[str], Awaitable[None]] | None = None,
        finish: Callable[[str], Awaitable[None]] | None = None,
    ) -> None:
        """Bind output, interruption discard, and normal response completion."""
        async with self._lock:
            if not self.started:
                raise RuntimeError("runtime is not accepting output configuration")
            session = self._sessions.get(session_id)
            if session is None:
                raise KeyError(f"unknown session {session_id!r}")
            session.context.metadata["audio_output"] = output
            for key, callback in (("audio_output_flush", flush), ("audio_output_finish", finish)):
                if callback is None:
                    session.context.metadata.pop(key, None)
                else:
                    session.context.metadata[key] = callback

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
        return await self._dispatch(session_id, build_frame)

    async def process(self, session_id: str, frame: Frame) -> tuple[Frame, ...]:
        return await self._dispatch(session_id, frame)

    async def _dispatch(
        self, session_id: str, source: Frame | Callable[[int], Frame]
    ) -> tuple[Frame, ...]:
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
        frame_type_name = type(source).__name__ if isinstance(source, Frame) else "Frame"

        def build_sequenced_frame(sequence: int) -> Frame:
            nonlocal frame_type_name
            assert callable(source)
            frame = source(sequence)
            frame_type_name = type(frame).__name__
            return frame

        try:
            with self.tracer.start_span("runtime.session.process", {"frame_type": frame_type_name}):
                result = (
                    await session.process(source)
                    if isinstance(source, Frame)
                    else await session.process_next(build_sequenced_frame)
                )
            if self._closing or self._closed:
                raise asyncio.CancelledError("runtime is shutting down")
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

    async def close_session(self, session_id: str) -> None:
        """Remove session admission before cancelling and releasing its resources."""
        async with self._lock:
            task = self._closing_sessions.get(session_id)
            if task is None:
                session = self._sessions.pop(session_id, None)
                if session is None:
                    return
                self._active_sessions.add(-1)
                self._session_closed.increment()
                task = asyncio.create_task(self._release(session))
                self._closing_sessions[session_id] = task
        await asyncio.shield(task)

    async def _release(self, session: RuntimeSession) -> None:
        try:
            try:
                if self._audio_ingress is not None:
                    await self._audio_ingress.remove_session(session.session_id)
            finally:
                try:
                    await session.close()
                finally:
                    owned = self._session_agents.get(session.session_id)
                    if owned is not None:
                        try:
                            await owned.pipeline.close()
                        finally:
                            owned.agent.stop()
        finally:
            self._session_agents.pop(session.session_id, None)
            self._closing_sessions.pop(session.session_id, None)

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

        @contextmanager
        def collect_cleanup_failure() -> Iterator[None]:
            try:
                yield
            except BaseException as error:
                failures.append(error)

        if self._audio_ingress is not None:
            with collect_cleanup_failure():
                await self._audio_ingress.stop_accepting()

        results = await asyncio.gather(
            *self._closing_sessions.values(),
            *(self.close_session(sid) for sid in self._sessions),
            return_exceptions=True,
        )
        failures.extend(result for result in results if isinstance(result, BaseException))

        await self._process_idle.wait()

        if self._audio_ingress is not None:
            with collect_cleanup_failure():
                await self._audio_ingress.close()

        for item in agents:
            with collect_cleanup_failure():
                await item.pipeline.close()
            with collect_cleanup_failure():
                if item.agent.state is not AgentState.STOPPED:
                    item.agent.stop()

        self._agents.clear()
        self._audio_ingress = None
        self._closed = True
        if failures:
            raise BaseExceptionGroup("runtime shutdown encountered failures", failures)

    async def __aenter__(self) -> Runtime:
        await self.start()
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.close()
