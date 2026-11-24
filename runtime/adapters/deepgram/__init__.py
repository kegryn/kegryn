"""Deepgram streaming speech recognition."""

from .client import DeepgramConfig
from .stt import DeepgramSpeechRecognizer

__all__ = ["DeepgramConfig", "DeepgramSpeechRecognizer"]
