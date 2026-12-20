"""AssemblyAI streaming speech recognition and synthesis."""

from .. import Provider
from .client import AssemblyAIConfig
from .stt import AssemblyAISpeechRecognizer
from .tts import AssemblyAISpeechSynthesizer
from .verification import verify

__all__ = [
    "provider",
    "AssemblyAIConfig",
    "AssemblyAISpeechRecognizer",
    "AssemblyAISpeechSynthesizer",
]

provider = Provider(
    stt=lambda key, model: AssemblyAISpeechRecognizer(
        AssemblyAIConfig(api_key=key, speech_model=model)
    ),
    verify=verify,
    validates_models=True,
)
