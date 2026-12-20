from __future__ import annotations

from enum import Enum


class SessionState(Enum):
    """States supported by a runtime session."""

    CREATED = "created"
    ACTIVE = "active"
    CLOSING = "closing"
    CLOSED = "closed"
    FAILED = "failed"
