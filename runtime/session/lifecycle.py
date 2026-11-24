"""Lifecycle state and transitions for runtime sessions."""

from enum import Enum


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
