"""Top-level lifecycle coordinator for agents, sessions, workers, and telemetry."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass
from time import monotonic

from .agents.agent import Agent
from .frames.base import Frame
from .pipeline.pipeline import Pipeline
from .session.factory import SessionFactory
from .session.realtime import RealtimeSession
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import Tracer
from .worker.pool import WorkerPool


@dataclass(slots=True)
class _AgentRuntime:
    agent: Agent
    sessions: SessionFactory
    pipeline: Pipeline


class Runtime:
    """Owns the process-level runtime lifecycle and routes work to sessions."""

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
        self._lock = asyncio.Lock()
        self._started = False
        self._closed = False
        self._processed = self.metrics.counter("runtime_frames_processed_total")
        self._failed = self.metrics.counter("runtime_frames_failed_total")
        self._active_sessions = self.metrics.gauge("runtime_sessions_active")
        self._process_duration = self.metrics.histogram("runtime_frame_processing_seconds")

    @property
    def started(self) -> bool:
        return self._started

    async def register_agent(self, agent: Agent, pipeline: Pipeline) -> None:
        """Register an agent and its isolated processor graph before startup."""
        async with self._lock:
            if self._started or self._closed:
                raise RuntimeError("agents can only be registered before runtime startup")
            if agent.agent_id in self._agents:
                raise ValueError(f"agent {agent.agent_id!r} is already registered")
            self._agents[agent.agent_id] = _AgentRuntime(
                agent=agent,
                sessions=SessionFactory(pipeline, self._workers),
                pipeline=pipeline,
            )

    async def start(self) -> None:
        async with self._lock:
            if self._closed:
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

    async def create_session(self, session_id: str, agent_id: str) -> RealtimeSession:
        async with self._lock:
            if not self._started or self._closed:
                raise RuntimeError("runtime is not accepting sessions")
            if session_id in self._sessions:
                raise ValueError(f"session {session_id!r} is already active")
            item = self._agents.get(agent_id)
            if item is None:
                raise KeyError(f"unknown agent {agent_id!r}")
            if item.agent.state.value != "running":
                raise RuntimeError(f"agent {agent_id!r} is not running")
            session = await item.sessions.create(session_id, agent_id)
            session.context.metadata["agent_instructions"] = item.agent.config.instructions
            session.context.metadata["agent_tools"] = item.agent.config.tools
            self._sessions[session_id] = session
            self._active_sessions.add(1)
            return session

    async def process(self, session_id: str, frame: Frame) -> tuple[Frame, ...]:
        """Process one frame while recording bounded-cardinality telemetry."""
        session = self._sessions.get(session_id)
        if session is None:
            raise KeyError(f"unknown session {session_id!r}")
        started_at = monotonic()
        try:
            with self.tracer.start_span(
                "runtime.session.process", {"frame_type": type(frame).__name__}
            ):
                result = await session.process(frame)
            self._processed.increment()
            return result
        except Exception:
            self._failed.increment()
            raise
        finally:
            self._process_duration.observe(monotonic() - started_at)

    async def close_session(self, session_id: str) -> None:
        async with self._lock:
            session = self._sessions.pop(session_id, None)
            owner = next(
                (item for item in self._agents.values() if session_id in item.sessions.sessions),
                None,
            )
        if session is None or owner is None:
            return
        try:
            await owner.sessions.close(session_id)
        finally:
            self._active_sessions.add(-1)

    async def close(self) -> None:
        """Stop admission, close sessions and processors, then stop workers."""
        async with self._lock:
            if self._closed:
                return
            self._closed = True
            agents = tuple(self._agents.values())
        failures: list[BaseException] = []
        for item in agents:
            try:
                await item.sessions.close_all()
            except BaseException as error:
                failures.append(error)
            try:
                await item.pipeline.close()
            except BaseException as error:
                failures.append(error)
            try:
                item.agent.stop()
            except BaseException as error:
                failures.append(error)
        self._sessions.clear()
        self._active_sessions.set(0)
        if self._workers.started:
            try:
                await self._workers.stop()
            except BaseException as error:
                failures.append(error)
        self._started = False
        if failures:
            raise BaseExceptionGroup("runtime shutdown encountered failures", failures)

    async def __aenter__(self) -> Runtime:
        await self.start()
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.close()
