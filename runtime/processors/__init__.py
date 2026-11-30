"""Shared abstractions and contracts for runtime pipeline processors."""

from .base import Processor
from .contracts import (
    AsyncCloseable,
    AudioOutput,
    InterruptibleAudioOutput,
    LanguageModel,
    ModelMessage,
    ModelToolCall,
    SessionCloseable,
    SpeechRecognizer,
    SpeechSynthesizer,
    StreamingLanguageModel,
    StreamingSpeechRecognizer,
    StreamingSpeechSynthesizer,
    TextDelta,
    ToolCallEvent,
    ToolDefinition,
    TranscriptEvent,
)

__all__ = [
    "AsyncCloseable",
    "AudioOutput",
    "InterruptibleAudioOutput",
    "LanguageModel",
    "ModelMessage",
    "ModelToolCall",
    "Processor",
    "SessionCloseable",
    "SpeechRecognizer",
    "SpeechSynthesizer",
    "StreamingLanguageModel",
    "StreamingSpeechRecognizer",
    "StreamingSpeechSynthesizer",
    "TextDelta",
    "ToolCallEvent",
    "ToolDefinition",
    "TranscriptEvent",
]
