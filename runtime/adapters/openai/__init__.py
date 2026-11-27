"""OpenAI streaming language and speech adapters."""

from .llm import OpenAILanguageModel
from .stt import OpenAISpeechRecognizer
from .tts import OpenAISpeechSynthesizer

__all__ = [
    "OpenAILanguageModel",
    "OpenAISpeechRecognizer",
    "OpenAISpeechSynthesizer",
]
