"""AssemblyAI streaming speech recognition and synthesis."""

from .client import AssemblyAIConfig
from .stt import AssemblyAISpeechRecognizer
from .tts import AssemblyAISpeechSynthesizer

__all__ = [
    "AssemblyAIConfig",
    "AssemblyAISpeechRecognizer",
    "AssemblyAISpeechSynthesizer",
]
