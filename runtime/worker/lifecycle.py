"""Worker lifecycle state and transitions."""

from enum import Enum


class WorkerState(Enum):
    """States supported by a worker instance."""

    CREATED = "created"
    RUNNING = "running"
    STOPPING = "stopping"
    STOPPED = "stopped"


class WorkerLifecycle:
    """Enforces valid, one-way worker lifecycle transitions."""

    def __init__(self) -> None:
        self._state = WorkerState.CREATED

    @property
    def state(self) -> WorkerState:
        """Return the current worker state."""
        return self._state

    def start(self) -> None:
        """Move a newly created worker into the running state."""
        if self._state is not WorkerState.CREATED:
            raise RuntimeError(f"cannot start a worker in state {self._state.value}")
        self._state = WorkerState.RUNNING

    def begin_stop(self) -> None:
        """Stop accepting work while allowing queued work to finish."""
        if self._state is not WorkerState.RUNNING:
            raise RuntimeError(f"cannot stop a worker in state {self._state.value}")
        self._state = WorkerState.STOPPING

    def stop(self) -> None:
        """Mark a created or stopping worker as stopped."""
        if self._state not in (WorkerState.CREATED, WorkerState.STOPPING):
            raise RuntimeError(f"cannot finish stopping a worker in state {self._state.value}")
        self._state = WorkerState.STOPPED
