"""Monotonic time helpers for runtime deadlines and durations."""

import math
import time


def monotonic_time() -> float:
    """Return the current monotonic clock value."""
    return time.monotonic()


def elapsed_time(started_at: float) -> float:
    """Return elapsed seconds since a monotonic start time."""
    return max(0.0, monotonic_time() - started_at)


def deadline_after(duration: float) -> float:
    """Return a monotonic deadline after a non-negative duration."""
    if not math.isfinite(duration) or duration < 0:
        raise ValueError("duration must be a finite, non-negative number")
    return monotonic_time() + duration


def remaining_time(deadline: float) -> float:
    """Return seconds remaining until a monotonic deadline, or zero if expired."""
    if not math.isfinite(deadline):
        raise ValueError("deadline must be finite")
    return max(0.0, deadline - monotonic_time())
