"""Cartesia streaming speech synthesis."""

from .. import Provider
from .client import CartesiaConfig
from .tts import CartesiaSpeechSynthesizer
from .verification import selection, verify

__all__ = ["provider", "CartesiaConfig", "CartesiaSpeechSynthesizer"]


def synthesize(key: str, model: str) -> CartesiaSpeechSynthesizer:
    model_id, voice_id = selection(model)
    return CartesiaSpeechSynthesizer(
        CartesiaConfig(api_key=key, model_id=model_id), voice_id=voice_id
    )


provider = Provider(tts=synthesize, verify=verify, validates_models=True)
