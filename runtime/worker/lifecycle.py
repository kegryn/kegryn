"""Worker lifecycle state and transitions."""

from enum import Enum


class WorkerState(Enum):
    """States supported by a worker instance."""

    CREATED = "created"
    RUNNING = "running"
    STOPPING = "stopping"
    STOPPED = "stopped"
    FAILED = "failed"


class WorkerLifecycle:
    """Enforces worker lifecycle transitions and retains fatal failures."""

    def __init__(self) -> None:
        self._state = WorkerState.CREATED
        self._failure: str | None = None

    @property
    def state(self) -> WorkerState:
        return self._state

    @property
    def failure(self) -> str | None:
        return self._failure

    def start(self) -> None:
        if self._state is not WorkerState.CREATED:
            raise RuntimeError(f"cannot start a worker in state {self._state.value}")
        self._state = WorkerState.RUNNING

    def begin_stop(self) -> None:
        if self._state is not WorkerState.RUNNING:
            raise RuntimeError(f"cannot stop a worker in state {self._state.value}")
        self._state = WorkerState.STOPPING

    def stop(self) -> None:
        if self._state not in (WorkerState.CREATED, WorkerState.STOPPING):
            raise RuntimeError(f"cannot finish stopping a worker in state {self._state.value}")
        self._state = WorkerState.STOPPED

    def fail(self, error: BaseException) -> None:
        if self._state is WorkerState.STOPPED:
            return
        self._failure = f"{type(error).__name__}: {error}"
        self._state = WorkerState.FAILED
