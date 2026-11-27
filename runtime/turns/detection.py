"""Convert voice-activity signals into conversational turn boundaries."""

from dataclasses import dataclass
from enum import Enum


class TurnEventType(Enum):
    """User speech boundary events."""

    STARTED = "started"
    ENDED = "ended"


@dataclass(frozen=True, slots=True)
class TurnEvent:
    """A detected conversational turn boundary."""

    type: TurnEventType
    timestamp: float


class TurnDetector:
    """Detect speech start and end from timestamped VAD activity."""

    def __init__(self, silence_timeout: float = 0.5) -> None:
        if silence_timeout <= 0:
            raise ValueError("silence_timeout must be positive")

        self._silence_timeout = silence_timeout
        self._active = False
        self._last_speech_at: float | None = None
        self._last_timestamp: float | None = None

    @property
    def active(self) -> bool:
        """Whether a user turn is currently considered active."""
        return self._active

    def update(self, is_speech: bool, timestamp: float) -> tuple[TurnEvent, ...]:
        """Consume one VAD result and return any resulting boundary events."""
        if self._last_timestamp is not None and timestamp < self._last_timestamp:
            raise ValueError("VAD timestamps must be monotonic")
        self._last_timestamp = timestamp

        if is_speech:
            self._last_speech_at = timestamp
            if not self._active:
                self._active = True
                return (TurnEvent(TurnEventType.STARTED, timestamp),)
            return ()

        if (
            self._active
            and self._last_speech_at is not None
            and timestamp - self._last_speech_at >= self._silence_timeout
        ):
            self._active = False
            self._last_speech_at = None
            return (TurnEvent(TurnEventType.ENDED, timestamp),)

        return ()
