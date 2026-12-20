"""ElevenLabs streaming speech synthesis."""

from .. import Provider
from .client import ElevenLabsConfig
from .tts import ElevenLabsSpeechSynthesizer
from .verification import selection, verify

__all__ = ["provider", "ElevenLabsConfig", "ElevenLabsSpeechSynthesizer"]


def synthesize(key: str, model: str) -> ElevenLabsSpeechSynthesizer:
    model_id, voice_id = selection(model)
    return ElevenLabsSpeechSynthesizer(
        ElevenLabsConfig(api_key=key, model_id=model_id), voice_id=voice_id
    )


provider = Provider(tts=synthesize, verify=verify, validates_models=True)
