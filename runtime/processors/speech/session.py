"""Per-session mutable state owned by the TTS processor."""

from __future__ import annotations

import asyncio


class TTSSessionState:
    """Store text buffers, audio sequence counters, and active tasks by session."""

    def __init__(self) -> None:
        self._text_buffers: dict[str, str] = {}
        self._audio_sequences: dict[str, int] = {}
        self._active_tasks: dict[str, asyncio.Task[object]] = {}

    def text_buffer(self, session_id: str) -> str:
        """Return buffered assistant text for a session."""
        return self._text_buffers.get(session_id, "")

    def set_text_buffer(self, session_id: str, value: str) -> None:
        """Store non-empty residual text, removing empty buffers."""
        if value:
            self._text_buffers[session_id] = value
        else:
            self._text_buffers.pop(session_id, None)

    def audio_sequence(self, session_id: str, initial: int) -> int:
        """Return the next sequence counter, initializing it on first use."""
        return self._audio_sequences.setdefault(session_id, initial)

    def set_audio_sequence(self, session_id: str, sequence: int) -> None:
        """Persist the next audio sequence counter."""
        self._audio_sequences[session_id] = sequence

    def active_task(self, session_id: str) -> asyncio.Task[object] | None:
        """Return the currently registered synthesis task."""
        return self._active_tasks.get(session_id)

    def set_active_task(self, session_id: str, task: asyncio.Task[object]) -> None:
        """Register the task currently synthesizing audio for a session."""
        self._active_tasks[session_id] = task

    def clear_turn(self, session_id: str) -> None:
        """Clear buffered text and sequence state at a new user turn."""
        self._text_buffers.pop(session_id, None)
        self._audio_sequences.pop(session_id, None)

    def clear_session(self, session_id: str) -> None:
        """Clear non-task state after a session ends."""
        self.clear_turn(session_id)

    def clear_all(self) -> None:
        """Clear all state after processor shutdown."""
        self._text_buffers.clear()
        self._audio_sequences.clear()
        self._active_tasks.clear()

    def clear_active_task(self, session_id: str, task: asyncio.Task[object]) -> None:
        """Remove a task only when it is still the registered task."""
        if self._active_tasks.get(session_id) is task:
            self._active_tasks.pop(session_id, None)

    def active_session_ids(self) -> tuple[str, ...]:
        """Return sessions with registered synthesis tasks."""
        return tuple(self._active_tasks)
