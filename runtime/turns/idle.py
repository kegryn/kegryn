"""Independent conversational silence and RTP liveness checks."""

from dataclasses import dataclass


@dataclass(slots=True)
class ConversationIdle:
    """Notify once per quiet interval, starting only after media arrives."""

    seconds: float = 10.0
    deadline: float | None = None
    _started: bool = False

    def observe(self, now: float, *, busy: bool) -> None:
        if busy or not self._started:
            self._started = True
            self.deadline = now + self.seconds

    def poll(self, now: float) -> bool:
        if self.deadline is None or now < self.deadline:
            return False
        self.deadline = None
        return True


def media_idle(now: float, last_packet: float) -> bool:
    return now - last_packet > 30
