"""Factory and registry owner for realtime runtime sessions."""

import asyncio

from ..pipeline.pipeline import Pipeline
from ..worker.pool import WorkerPool
from .registry import SessionRegistry
from .session import RuntimeSession


class SessionFactory:
    """Creates, tracks, and tears down active runtime sessions."""

    def __init__(self, pipeline: Pipeline, workers: WorkerPool) -> None:
        self._pipeline = pipeline
        self._workers = workers
        self._sessions: SessionRegistry[RuntimeSession] = SessionRegistry()
        self._lock = asyncio.Lock()
        self._closing = False
        self._closing_sessions: set[str] = set()

    @property
    def sessions(self) -> SessionRegistry[RuntimeSession]:
        return self._sessions

    async def create(self, session_id: str, agent_id: str) -> RuntimeSession:
        """Create a session only while this factory accepts new sessions."""
        async with self._lock:
            if self._closing:
                raise RuntimeError("session factory is closing")
            if not self._workers.started:
                raise RuntimeError("worker pool must be started before creating sessions")
            session = RuntimeSession(session_id, agent_id, self._pipeline, self._workers)
            session.start()
            self._sessions.register(session_id, session)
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
        """Stop creation and close every registered or already-closing session."""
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
