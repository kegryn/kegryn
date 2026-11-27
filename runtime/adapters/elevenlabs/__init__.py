"""ElevenLabs streaming speech synthesis."""

from .client import ElevenLabsConfig
from .tts import ElevenLabsSpeechSynthesizer

__all__ = ["ElevenLabsConfig", "ElevenLabsSpeechSynthesizer"]
