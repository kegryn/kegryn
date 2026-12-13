"""Deepgram streaming speech recognition and synthesis."""

from .. import Provider
from .client import DeepgramConfig
from .stt import DeepgramSpeechRecognizer
from .tts import DeepgramSpeechSynthesizer
from .verification import verify

__all__ = [
    "provider",
    "DeepgramConfig",
    "DeepgramSpeechRecognizer",
    "DeepgramSpeechSynthesizer",
]

provider = Provider(
    stt=lambda key, model: DeepgramSpeechRecognizer(DeepgramConfig(api_key=key, model=model)),
    tts=lambda key, model: DeepgramSpeechSynthesizer(DeepgramConfig(api_key=key), voice=model),
    verify=verify,
    validates_models=True,
)
