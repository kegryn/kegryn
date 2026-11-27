"""Top-level lifecycle coordinator for agents, sessions, workers, and telemetry."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from time import monotonic

from .agents.agent import Agent
from .audio.input import AudioInput
from .frames.audio import AudioFrame
from .frames.base import Frame
from .frames.control import ControlFrame
from .pipeline.pipeline import Pipeline
from .processors.contracts import AudioOutput
from .session.factory import SessionFactory
from .session.realtime import RealtimeSession
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import Tracer
from .turns.detection import TurnEventType
from .turns.manager import TurnManager
from .worker.pool import WorkerPool


@dataclass(slots=True)
class _AgentRuntime:
    """Resources owned by one registered agent."""

    agent: Agent
    sessions: SessionFactory
    pipeline: Pipeline


class Runtime:
    """Own process lifecycle and coordinate admission, sessions, and shutdown."""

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
        self._lock = asyncio.Lock()
        self._started = False
        self._closing = False
        self._closed = False
        self._shutdown_task: asyncio.Task[None] | None = None
        self._audio_input: AudioInput | None = None
        self._audio_tasks: set[asyncio.Task[None]] = set()
        self._inflight_processes: set[asyncio.Task[object]] = set()
        self._process_idle = asyncio.Event()
        self._process_idle.set()
        self._audio_turns: dict[str, TurnManager] = {}
        self._audio_timestamps: dict[str, float] = {}
        self._turn_started_at: dict[str, float] = {}
        self._active_sessions = self.metrics.gauge("runtime_sessions_active")
        self._process_duration = self.metrics.histogram("runtime_frame_processing_seconds")
        self._audio_failed = self.metrics.counter("runtime_audio_ingress_failures_total")
        self._audio_chunks = self.metrics.counter("runtime_audio_ingress_chunks_total")
        self._audio_processing = self.metrics.histogram("runtime_audio_processing_seconds")
        self._audio_queue_depth = self.metrics.gauge("runtime_audio_queue_depth")
        self._audio_backpressure = self.metrics.counter("runtime_audio_backpressure_events_total")
        self._audio_discarded = self.metrics.counter("runtime_audio_discarded_chunks_total")
        self._audio_backpressure_seen = 0
        self._vad_windows = self.metrics.counter("runtime_vad_windows_total")
        self._vad_speech = self.metrics.counter("runtime_vad_speech_windows_total")
        self._turn_interruptions = self.metrics.counter("runtime_turn_interruptions_total")
        self._turn_duration = self.metrics.histogram("runtime_turn_duration_seconds")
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
        if self._audio_input is not None:
            raise ValueError("audio ingress is already attached")
        self._audio_input = audio_input

    async def register_agent(self, agent: Agent, pipeline: Pipeline) -> None:
        """Register an agent and its isolated processor graph before startup."""
        async with self._lock:
            if self._started or self._closing or self._closed:
                raise RuntimeError("agents can only be registered before runtime startup")
            if agent.agent_id in self._agents:
                raise ValueError(f"agent {agent.agent_id!r} is already registered")
            pipeline.configure_telemetry(self.metrics, self.tracer)
            self._agents[agent.agent_id] = _AgentRuntime(
                agent=agent,
                sessions=SessionFactory(pipeline, self._workers),
                pipeline=pipeline,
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
            if self._audio_input is not None:
                task = asyncio.create_task(
                    self._dispatch_audio(),
                    name="kegryn-runtime-audio-ingress",
                )
                self._audio_tasks.add(task)
                task.add_done_callback(self._audio_tasks.discard)

    async def create_session(self, session_id: str, agent_id: str) -> RealtimeSession:
        """Create a session while holding the runtime admission lock."""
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

            session = await item.sessions.create(session_id, agent_id)
            session.context.metadata["agent_instructions"] = item.agent.config.instructions
            session.context.metadata["agent_tools"] = item.agent.config.tools
            session.context.metrics = self.metrics
            self._sessions[session_id] = session
            self._session_owners[session_id] = item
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
            session = self._sessions.get(session_id)
            if session is None:
                raise KeyError(f"unknown session {session_id!r}")
            session.context.metadata["audio_output"] = output
            if flush is not None:
                session.context.metadata["audio_output_flush"] = flush
            else:
                session.context.metadata.pop("audio_output_flush", None)

    async def interrupt_session(
        self,
        session_id: str,
        *,
        reason: str = "user_speech",
    ) -> tuple[Frame, ...]:
        """Interrupt current work and flush assistant output for a session."""
        async with self._lock:
            session = self._sessions.get(session_id)
            if not self.started or session is None:
                raise RuntimeError("runtime session is not accepting interruptions")
            sequence = session.last_sequence + 1
        return await self.process(
            session_id,
            ControlFrame(
                session_id=session_id,
                sequence=sequence,
                action="user_turn_started",
                reason=reason,
            ),
        )

    async def process(self, session_id: str, frame: Frame) -> tuple[Frame, ...]:
        """Admit work only while running and record processing telemetry."""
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
        try:
            with self.tracer.start_span(
                "runtime.session.process", {"frame_type": type(frame).__name__}
            ):
                result = await session.process(frame)
            if self._closing or self._closed:
                raise RuntimeError("runtime is shutting down")
            self.metrics.counter(
                "runtime_frames_processed_total",
                {"frame_type": type(frame).__name__},
            ).increment()
            return result
        except asyncio.CancelledError:
            self.metrics.counter(
                "runtime_frames_cancelled_total",
                {"frame_type": type(frame).__name__},
            ).increment()
            raise
        except Exception:
            self.metrics.counter(
                "runtime_frames_failed_total",
                {"frame_type": type(frame).__name__},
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
            if session is not None and owner is not None:
                self._active_sessions.add(-1)
                self._session_closed.increment()
        if session is None or owner is None:
            return

        try:
            await owner.sessions.close(session_id)
        finally:
            self._audio_turns.pop(session_id, None)
            self._audio_timestamps.pop(session_id, None)
            self._turn_started_at.pop(session_id, None)
            if self._audio_input is not None:
                await self._audio_input.processor.remove_session(session_id)

    async def _dispatch_audio(self) -> None:
        """Normalize ingress audio, detect turns, and dispatch session frames."""
        audio_input = self._audio_input
        if audio_input is None:
            return

        while True:
            chunk = await audio_input.receive_raw()
            self._audio_queue_depth.set(audio_input.queue_depth)
            backpressure = audio_input.backpressure_count
            if backpressure > self._audio_backpressure_seen:
                self._audio_backpressure.increment(backpressure - self._audio_backpressure_seen)
                self._audio_backpressure_seen = backpressure
            try:
                async with self._lock:
                    session = self._sessions.get(chunk.session_id)
                    if not self.started or session is None:
                        self._audio_discarded.increment()
                        continue

                audio_started = monotonic()
                result = await audio_input.processor.process(
                    chunk.session_id,
                    chunk.data,
                )
                self._audio_chunks.increment()
                self._audio_processing.observe(monotonic() - audio_started)
                self._vad_windows.increment(len(result.vad))
                self._vad_speech.increment(sum(1 for item in result.vad if item.is_speech))
                turn_manager = self._audio_turns.setdefault(
                    chunk.session_id,
                    TurnManager(),
                )
                window_samples = {8000: 256, 16000: 512}[result.sample_rate]
                window_duration = window_samples / result.sample_rate
                timestamp = max(
                    monotonic(),
                    self._audio_timestamps.get(chunk.session_id, 0.0),
                )

                if chunk.speech_started:
                    timestamp = max(
                        monotonic(),
                        self._audio_timestamps.get(chunk.session_id, 0.0),
                    )
                    turn_manager.update_speech(True, timestamp)
                    self._audio_timestamps[chunk.session_id] = timestamp
                    self._turn_started_at.setdefault(chunk.session_id, timestamp)
                    self._turn_interruptions.increment()
                    await self.interrupt_session(chunk.session_id)

                for detection in result.vad:
                    timestamp = max(
                        timestamp,
                        self._audio_timestamps.get(chunk.session_id, timestamp) + window_duration,
                    )
                    self._audio_timestamps[chunk.session_id] = timestamp
                    events = turn_manager.update_speech(
                        detection.is_speech,
                        timestamp,
                    )
                    for event in events:
                        if event.type is TurnEventType.STARTED:
                            self._turn_started_at[chunk.session_id] = timestamp
                            if not chunk.speech_started:
                                self._turn_interruptions.increment()
                                await self.interrupt_session(chunk.session_id)
                        elif event.type is TurnEventType.ENDED:
                            turn_started = self._turn_started_at.pop(chunk.session_id, None)
                            if turn_started is not None:
                                self._turn_duration.observe(timestamp - turn_started)
                            async with self._lock:
                                current = self._sessions.get(chunk.session_id)
                                if not self.started or current is None:
                                    break
                                sequence = current.last_sequence + 1
                            await self.process(
                                chunk.session_id,
                                ControlFrame(
                                    session_id=chunk.session_id,
                                    sequence=sequence,
                                    action="user_turn_ended",
                                ),
                            )

                async with self._lock:
                    current = self._sessions.get(chunk.session_id)
                    if not self.started or current is None:
                        continue
                    sequence = current.last_sequence + 1

                frame = AudioFrame(
                    session_id=chunk.session_id,
                    sequence=sequence,
                    data=result.pcm,
                    sample_rate=result.sample_rate,
                    channels=result.channels,
                )
                await self.process(chunk.session_id, frame)
            except asyncio.CancelledError:
                raise
            except Exception:
                self._audio_failed.increment()
                self._audio_discarded.increment()
            finally:
                audio_input.task_done()
                self._audio_queue_depth.set(audio_input.queue_depth)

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

        if self._audio_input is not None:
            try:
                await self._audio_input.close()
                self._audio_queue_depth.set(self._audio_input.queue_depth)
                self._audio_discarded.increment(self._audio_input.discarded_count)
            except BaseException as error:
                failures.append(error)

        await self._process_idle.wait()

        for item in agents:
            try:
                await item.sessions.close_all()
            except BaseException as error:
                failures.append(error)

        if self._audio_input is not None:
            try:
                await self._audio_input.processor.close()
            except BaseException as error:
                failures.append(error)
        self._audio_turns.clear()
        self._audio_timestamps.clear()
        self._turn_started_at.clear()

        async with self._lock:
            self._sessions.clear()
            self._session_owners.clear()
            self._active_sessions.set(0)

        for item in agents:
            try:
                await item.pipeline.close()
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
