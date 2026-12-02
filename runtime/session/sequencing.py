"""Atomic per-session frame sequence reservation."""

from __future__ import annotations

import asyncio


class FrameSequence:
    """Reserve unique, monotonically increasing frame sequence numbers."""

    def __init__(self, *, initial: int = -1) -> None:
        if initial < -1:
            raise ValueError("initial sequence must be at least -1")
        self._last_reserved = initial
        self._lock = asyncio.Lock()

    @property
    def last_reserved(self) -> int:
        """Return the most recently reserved sequence number."""
        return self._last_reserved

    async def reserve(self) -> int:
        """Atomically reserve and return the next sequence number."""
        async with self._lock:
            self._last_reserved += 1
            return self._last_reserved
