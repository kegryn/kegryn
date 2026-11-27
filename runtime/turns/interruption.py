"""Cancel assistant output when the user barges in."""

import asyncio


class InterruptionController:
    """Tracks and cancels the active assistant response task."""

    def __init__(self) -> None:
        self._response_task: asyncio.Task[object] | None = None

    @property
    def responding(self) -> bool:
        """Whether an unfinished assistant response is registered."""
        return self._response_task is not None and not self._response_task.done()

    def start_response(self, task: asyncio.Task[object]) -> None:
        """Register the task responsible for the current assistant response."""
        if self.responding:
            raise RuntimeError("an assistant response is already active")
        self._response_task = task

    def finish_response(self) -> None:
        """Clear a completed response task."""
        if self._response_task is not None and not self._response_task.done():
            raise RuntimeError("cannot finish an assistant response that is still running")
        self._response_task = None

    def interrupt(self) -> bool:
        """Cancel the active response, returning whether one was interrupted."""
        if not self.responding:
            self._response_task = None
            return False

        task = self._response_task
        self._response_task = None
        task.cancel()
        return True
