"""Domain types for the Go control-plane bridge."""

from dataclasses import dataclass
from datetime import datetime


@dataclass(frozen=True, slots=True)
class ToolAuthorization:
    """A short-lived authorization for exactly one tool operation."""

    token: str
    expires_at: datetime
