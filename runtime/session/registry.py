"""In-memory registry for active runtime sessions."""

from typing import Generic, TypeVar

SessionT = TypeVar("SessionT")


class SessionRegistry(Generic[SessionT]):
    """Stores active sessions by their runtime session ID."""

    def __init__(self) -> None:
        self._sessions: dict[str, SessionT] = {}

    def register(self, session_id: str, session: SessionT) -> None:
        """Register a session, rejecting duplicate active IDs."""
        if session_id in self._sessions:
            raise ValueError(f"session {session_id!r} is already registered")
        self._sessions[session_id] = session

    def get(self, session_id: str) -> SessionT:
        """Return a registered session or raise KeyError."""
        return self._sessions[session_id]

    def remove(self, session_id: str) -> SessionT | None:
        """Remove and return a session, or return None when absent."""
        return self._sessions.pop(session_id, None)

    def __contains__(self, session_id: str) -> bool:
        return session_id in self._sessions

    def __len__(self) -> int:
        return len(self._sessions)
