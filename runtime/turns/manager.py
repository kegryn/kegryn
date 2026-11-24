"""Coordinate user turns and assistant-response interruption."""

import asyncio
from enum import Enum

from .detection import TurnDetector, TurnEvent, TurnEventType
from .interruption import InterruptionController


class TurnState(Enum):
    """High-level conversational turn state."""

    IDLE = "idle"
    USER_SPEAKING = "user_speaking"
    ASSISTANT_SPEAKING = "assistant_speaking"


class TurnManager:
    """Owns turn state while delegating VAD and cancellation mechanics."""

    def __init__(
        self,
        detector: TurnDetector | None = None,
        interruption: InterruptionController | None = None,
    ) -> None:
        self._detector = detector or TurnDetector()
        self._interruption = interruption or InterruptionController()
        self._state = TurnState.IDLE

    @property
    def state(self) -> TurnState:
        """Return the current conversational turn state."""
        return self._state

    def update_speech(self, is_speech: bool, timestamp: float) -> tuple[TurnEvent, ...]:
        """Apply a VAD result and update conversational state."""
        events = self._detector.update(is_speech, timestamp)
        for event in events:
            if event.type is TurnEventType.STARTED:
                self._interruption.interrupt()
                self._state = TurnState.USER_SPEAKING
            elif event.type is TurnEventType.ENDED:
                self._state = TurnState.IDLE
        return events

    def start_response(self, task: asyncio.Task[object]) -> None:
        """Mark an assistant response as active."""
        if self._state is TurnState.USER_SPEAKING:
            raise RuntimeError("cannot start an assistant response while the user is speaking")
        self._interruption.start_response(task)
        self._state = TurnState.ASSISTANT_SPEAKING

    def finish_response(self) -> None:
        """Clear a completed response without overwriting a new user turn."""
        self._interruption.finish_response()
        if self._state is TurnState.ASSISTANT_SPEAKING:
            self._state = TurnState.IDLE
