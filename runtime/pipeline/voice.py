"""Canonical streaming voice pipeline composition."""

from ..audio.streaming import StreamingAudioProcessor
from ..processors.base import Processor
from ..processors.contracts import AudioOutput, LanguageModel, SpeechRecognizer, SpeechSynthesizer
from ..processors.language.generation import LLMGenerationProcessor
from ..processors.speech.output import AudioOutputProcessor
from ..processors.speech.stt import STTProcessor
from ..processors.speech.tts import TTSProcessor
from ..processors.speech.vad import VADProcessor
from ..processors.tools.execution import ToolAuthorizer, ToolGateway, ToolInvocationProcessor
from ..privacy.processor import PIIAnonymizationProcessor
from .pipeline import Pipeline


def build_voice_pipeline(
    audio: StreamingAudioProcessor,
    recognizer: SpeechRecognizer,
    model: LanguageModel,
    synthesizer: SpeechSynthesizer,
    output: AudioOutput,
    *,
    privacy_processor: PIIAnonymizationProcessor | None = None,
    tool_authorizer: ToolAuthorizer | None = None,
    tool_gateway: ToolGateway | None = None,
) -> Pipeline:
    """Compose the voice stages with optional transcript anonymization.

    When configured, transcript privacy runs after STT and before LLM
    generation so downstream model and tool execution receive sanitized text.
    Provider clients and the privacy processor are injected through explicit
    boundaries; the pipeline remains independent of vendor SDKs.
    """
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    processors: list[Processor] = [
        VADProcessor(audio),
        STTProcessor(recognizer),
    ]
    if privacy_processor is not None:
        processors.append(privacy_processor)
    processors.append(LLMGenerationProcessor(model))

    if tool_authorizer is not None and tool_gateway is not None:
        processors.append(ToolInvocationProcessor(tool_authorizer, tool_gateway))
    processors.extend((TTSProcessor(synthesizer), AudioOutputProcessor(output)))
    return Pipeline(processors)
