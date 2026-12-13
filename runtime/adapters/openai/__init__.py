"""OpenAI streaming language and speech adapters."""

from .. import Provider
from .llm import OpenAILanguageModel
from .stt import OpenAISpeechRecognizer
from .tts import OpenAISpeechSynthesizer
from .verification import verify

__all__ = [
    "provider",
    "OpenAILanguageModel",
    "OpenAISpeechRecognizer",
    "OpenAISpeechSynthesizer",
]

provider = Provider(
    llm=lambda key, model, instructions: OpenAILanguageModel(
        key, model=model, instructions=instructions
    ),
    tts=lambda key, model: OpenAISpeechSynthesizer(key, model=model),
    verify=verify,
    validates_models=True,
)
