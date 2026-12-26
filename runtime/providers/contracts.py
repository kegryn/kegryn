from __future__ import annotations

from collections.abc import AsyncIterator, Awaitable, Callable, Mapping, Sequence
from dataclasses import dataclass, field
from datetime import datetime
from typing import Protocol

from ..context.conversation import ModelMessage
from ..frames.audio import AudioFrame
from .events import TextDelta, ToolCallEvent, TranscriptEvent


class ToolUnavailable(RuntimeError):
    """The control plane could not authorize or complete a tool request."""


@dataclass(frozen=True, slots=True)
class ToolDefinition:
    """Agent-approved tool declaration exposed to a language model."""

    name: str
    description: str
    operation: str
    parameters: Mapping[str, object]

    def __post_init__(self) -> None:
        if not self.name.strip() or not self.operation.strip():
            raise ValueError("tool name and operation must not be empty")


class AsyncCloseable(Protocol):
    """Resource-owning provider that supports asynchronous cleanup."""

    async def close(self) -> None:
        """Release provider connection resources."""


class SessionCloseable(Protocol):
    """Provider that can release resources belonging to one session."""

    async def close_session(self, session_id: str) -> None:
        """Release resources associated with one session."""


class StreamingSpeechRecognizer(Protocol):
    """Consumes live audio chunks and emits transcript events."""

    def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        """Transcribe a live audio stream."""


class LanguageModel(Protocol):
    """Generates assistant text from a user utterance."""

    async def generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> str:
        """Generate one assistant response."""


class StreamingLanguageModel(Protocol):
    """Generates text and completed tool-call events incrementally."""

    def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
        tools: Sequence[ToolDefinition] = (),
        messages: Sequence[ModelMessage] = (),
    ) -> AsyncIterator[TextDelta | ToolCallEvent]:
        """Stream text deltas and provider-neutral tool calls."""


class SpeechSynthesizer(Protocol):
    """Synthesizes assistant text into an audio frame."""

    async def synthesize(self, text: str, *, session_id: str, sequence: int) -> AudioFrame:
        """Synthesize speech for one response."""


class StreamingSpeechSynthesizer(Protocol):
    """Synthesizes assistant text into a stream of audio frames."""

    def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Stream audio chunks for one response."""


AudioOutput = Callable[[AudioFrame], Awaitable[None]]


@dataclass(frozen=True, slots=True)
class ToolAuthorization:
    """A short-lived authorization for exactly one tool operation."""

    token: str = field(repr=False)
    expires_at: datetime
