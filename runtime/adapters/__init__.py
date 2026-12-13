"""Vendor-specific integrations for the Kegryn voice runtime."""

from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from ..pipeline.contracts import LanguageModel, SpeechSynthesizer, StreamingSpeechRecognizer
from .events import TextDelta, TranscriptEvent
from .verification import Selections

__all__ = ["Provider", "TextDelta", "TranscriptEvent"]


@dataclass(frozen=True, slots=True)
class Provider:
    stt: Callable[[str, str], StreamingSpeechRecognizer] | None = None
    llm: Callable[[str, str, str], LanguageModel] | None = None
    tts: Callable[[str, str], SpeechSynthesizer] | None = None
    verify: Callable[[str, Selections], Awaitable[None]] | None = None
    validates_models: bool = False

    @property
    def roles(self) -> tuple[str, ...]:
        return tuple(role for role in ("stt", "llm", "tts") if getattr(self, role) is not None)
