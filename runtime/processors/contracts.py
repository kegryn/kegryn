"""Provider and transport contracts consumed by pipeline stages."""

from collections.abc import Awaitable, Callable
from typing import Protocol

from ..frames.audio import AudioFrame


class SpeechRecognizer(Protocol):
    """Converts a completed user utterance into text."""

    async def transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int,
    ) -> str:
        """Transcribe one buffered utterance."""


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


class SpeechSynthesizer(Protocol):
    """Synthesizes assistant text into an audio frame."""

    async def synthesize(self, text: str, *, session_id: str, sequence: int) -> AudioFrame:
        """Synthesize speech for one response."""


AudioOutput = Callable[[AudioFrame], Awaitable[None]]
