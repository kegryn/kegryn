"""Provider-neutral events and capability contracts used inside agent implementations."""

from __future__ import annotations

from collections.abc import AsyncIterator, Sequence
from dataclasses import dataclass
from typing import Protocol

from ..frames.audio import AudioFrame


@dataclass(frozen=True, slots=True)
class TranscriptEvent:
    """Partial or finalized speech recognition result."""

    text: str
    is_final: bool
    speech_final: bool = False


@dataclass(frozen=True, slots=True)
class TextDelta:
    """Incremental text emitted by a provider."""

    text: str
    is_final: bool = False


@dataclass(frozen=True, slots=True)
class ToolCallEvent:
    """Provider-neutral completed function/tool call."""

    call_id: str
    name: str
    arguments: dict[str, object]


@dataclass(frozen=True, slots=True)
class ModelToolCall:
    """Tool call retained in provider conversation history."""

    call_id: str
    name: str
    arguments: dict[str, object]


@dataclass(frozen=True, slots=True)
class ModelMessage:
    """Provider-independent message used to continue a tool-enabled turn."""

    role: str
    content: str = ""
    tool_calls: tuple[ModelToolCall, ...] = ()
    tool_call_id: str | None = None
    name: str | None = None


class AsyncCloseable(Protocol):
    """Resource-owning provider that supports asynchronous cleanup."""

    async def close(self) -> None:
        """Release provider connection resources."""


class SpeechRecognizer(Protocol):
    """Provider capability for transcribing a completed audio segment."""

    async def transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int,
    ) -> str:
        """Transcribe one audio segment."""


class StreamingSpeechRecognizer(Protocol):
    """Provider capability for streaming transcription events."""

    def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        """Transcribe a live audio stream."""


class LanguageModel(Protocol):
    """Provider capability for generating a response."""

    async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
        """Generate one assistant response."""


class StreamingLanguageModel(Protocol):
    """Provider capability for streaming text and tool-call events."""

    def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
        tools: Sequence[object] = (),
        messages: Sequence[ModelMessage] = (),
    ) -> AsyncIterator[TextDelta | ToolCallEvent]:
        """Stream provider events for one conversational turn."""


class SpeechSynthesizer(Protocol):
    """Provider capability for synthesizing assistant speech."""

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        """Synthesize speech for one response."""


class StreamingSpeechSynthesizer(Protocol):
    """Provider capability for streaming assistant speech."""

    def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Stream audio chunks for one response."""
