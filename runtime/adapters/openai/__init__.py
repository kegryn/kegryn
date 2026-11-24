"""OpenAI streaming language and speech adapters."""

from .llm import OpenAILanguageModel
from .tts import OpenAISpeechSynthesizer

__all__ = ["OpenAILanguageModel", "OpenAISpeechSynthesizer"]
