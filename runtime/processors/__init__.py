"""Composable voice pipeline processor stages."""

from .audio import AudioProcessor
from .base import Processor
from .contracts import (
    LanguageModel,
    SpeechRecognizer,
    SpeechSynthesizer,
    StreamingLanguageModel,
    StreamingSpeechRecognizer,
    StreamingSpeechSynthesizer,
)
from .generation import LLMGenerationProcessor
from .llm import LLMProcessor
from .output import AudioOutputProcessor
from .stt import STTProcessor
from .text import TextProcessor
from .tts import TTSProcessor
from .vad import VADProcessor

__all__ = [
    "AudioProcessor",
    "AudioOutputProcessor",
    "LanguageModel",
    "LLMGenerationProcessor",
    "LLMProcessor",
    "Processor",
    "SpeechRecognizer",
    "SpeechSynthesizer",
    "StreamingLanguageModel",
    "StreamingSpeechRecognizer",
    "StreamingSpeechSynthesizer",
    "STTProcessor",
    "TextProcessor",
    "TTSProcessor",
    "VADProcessor",
]
