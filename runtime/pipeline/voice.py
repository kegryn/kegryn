"""Canonical streaming voice pipeline composition."""

from ..audio.streaming import StreamingAudioProcessor
from ..processors.contracts import AudioOutput, LanguageModel, SpeechRecognizer, SpeechSynthesizer
from ..processors.generation import LLMGenerationProcessor
from ..processors.output import AudioOutputProcessor
from ..processors.stt import STTProcessor
from ..processors.tts import TTSProcessor
from ..processors.vad import VADProcessor
from .pipeline import Pipeline


def build_voice_pipeline(
    audio: StreamingAudioProcessor,
    recognizer: SpeechRecognizer,
    model: LanguageModel,
    synthesizer: SpeechSynthesizer,
    output: AudioOutput,
) -> Pipeline:
    """Compose VAD/turn detection, STT, LLM, TTS, and audio output stages.

    Provider clients are injected through async protocols. The pipeline remains
    independent of vendor SDKs and can be tested with deterministic fakes.
    """
    return Pipeline(
        (
            VADProcessor(audio),
            STTProcessor(recognizer),
            LLMGenerationProcessor(model),
            TTSProcessor(synthesizer),
            AudioOutputProcessor(output),
        )
    )
