"""Deepgram streaming speech recognition and synthesis."""

from .client import DeepgramConfig
from .stt import DeepgramSpeechRecognizer
from .tts import DeepgramSpeechSynthesizer

__all__ = [
    "DeepgramConfig",
    "DeepgramSpeechRecognizer",
    "DeepgramSpeechSynthesizer",
]
