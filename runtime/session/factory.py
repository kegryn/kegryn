"""Factory and registry owner for realtime agent sessions."""

import asyncio

from ..agents.execution import AgentExecution, AgentSessionContext
from ..worker.pool import WorkerPool
from .realtime import RealtimeSession
from .registry import SessionRegistry


class SessionFactory:
    """Creates, tracks, and tears down active realtime agent sessions."""

    def __init__(self, execution: AgentExecution, workers: WorkerPool) -> None:
        self._execution = execution
        self._workers = workers
        self._sessions: SessionRegistry[RealtimeSession] = SessionRegistry()
        self._lock = asyncio.Lock()
        self._closing = False
        self._closing_sessions: set[str] = set()

    @property
    def sessions(self) -> SessionRegistry[RealtimeSession]:
        return self._sessions

    async def create(self, context: AgentSessionContext) -> RealtimeSession:
        """Open a conversation and register its session atomically."""
        async with self._lock:
            if self._closing:
                raise RuntimeError("session factory is closing")
            if not self._workers.started:
                raise RuntimeError("worker pool must be started before creating sessions")
            if context.session_id in self._sessions:
                raise ValueError(f"session {context.session_id!r} already exists")

            conversation = await self._execution.open_session(context)
            session = RealtimeSession(
                context.session_id,
                context.agent_id,
                conversation,
                self._workers,
            )
            try:
                session.start()
                self._sessions.register(context.session_id, session)
            except BaseException:
                await conversation.close()
                raise
            return session

    async def close(self, session_id: str) -> None:
        """Close and unregister one session; repeated closes are harmless."""
        async with self._lock:
            if session_id in self._closing_sessions:
                session = None
            elif session_id in self._sessions:
                session = self._sessions.get(session_id)
                self._closing_sessions.add(session_id)
            else:
                session = None
        if session is None:
            return

        try:
            await session.close()
        finally:
            async with self._lock:
                self._sessions.remove(session_id)
                self._closing_sessions.discard(session_id)

    async def close_all(self) -> None:
        """Stop creation and close every registered session."""
        async with self._lock:
            self._closing = True
            sessions = self._sessions.values()

        results = await asyncio.gather(
            *(session.close() for session in sessions),
            return_exceptions=True,
        )
        async with self._lock:
            for session in sessions:
                self._sessions.remove(session.session_id)
            self._closing_sessions.clear()

        failures = [result for result in results if isinstance(result, BaseException)]
        if failures:
            raise BaseExceptionGroup("one or more sessions failed to close", failures)
