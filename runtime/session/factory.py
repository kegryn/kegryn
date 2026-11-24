"""Factory and registry owner for realtime runtime sessions."""

import asyncio

from runtime.pipeline.pipeline import Pipeline
from runtime.worker.pool import WorkerPool

from .realtime import RealtimeSession
from .registry import SessionRegistry


class SessionFactory:
    """Creates, tracks, and tears down active realtime sessions."""

    def __init__(self, pipeline: Pipeline, workers: WorkerPool) -> None:
        self._pipeline = pipeline
        self._workers = workers
        self._sessions: SessionRegistry[RealtimeSession] = SessionRegistry()
        self._lock = asyncio.Lock()

    @property
    def sessions(self) -> SessionRegistry[RealtimeSession]:
        return self._sessions

    async def create(self, session_id: str, agent_id: str) -> RealtimeSession:
        """Create and register a session, rejecting duplicate IDs."""
        if not self._workers.started:
            raise RuntimeError("worker pool must be started before creating sessions")
        async with self._lock:
            session = RealtimeSession(session_id, agent_id, self._pipeline, self._workers)
            session.start()
            self._sessions.register(session_id, session)
            return session

    async def close(self, session_id: str) -> None:
        """Close and unregister a session; unknown IDs are harmless."""
        async with self._lock:
            session = self._sessions.get(session_id) if session_id in self._sessions else None
        if session is None:
            return
        try:
            await session.close()
        finally:
            async with self._lock:
                self._sessions.remove(session_id)

    async def close_all(self) -> None:
        """Close every active session, attempting all cleanups."""
        async with self._lock:
            sessions = self._sessions.values()
        results = await asyncio.gather(
            *(session.close() for session in sessions), return_exceptions=True
        )
        async with self._lock:
            for session in sessions:
                self._sessions.remove(session.session_id)
        failures = [result for result in results if isinstance(result, BaseException)]
        if failures:
            raise ExceptionGroup("one or more sessions failed to close", failures)
