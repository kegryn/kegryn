"Canonical streaming voice pipeline composition."

from ..privacy.processor import PIIAnonymizationProcessor
from ..processors.base import Processor
from ..processors.contracts import (
    AudioOutput,
    LanguageModel,
    SpeechSynthesizer,
    StreamingSpeechRecognizer,
)
from ..processors.language.generation import LLMGenerationProcessor
from ..processors.speech.output import AudioOutputProcessor
from ..processors.speech.stt import STTProcessor
from ..processors.speech.tts import TTSProcessor
from ..processors.tools.execution import ToolAuthorizer, ToolGateway, ToolInvocationProcessor
from .pipeline import Pipeline


def build_voice_pipeline(
    recognizer: StreamingSpeechRecognizer,
    model: LanguageModel,
    synthesizer: SpeechSynthesizer,
    output: AudioOutput,
    *,
    privacy_processor: PIIAnonymizationProcessor | None = None,
    tool_authorizer: ToolAuthorizer | None = None,
    tool_gateway: ToolGateway | None = None,
) -> Pipeline:
    """Compose STT → optional privacy → LLM → optional tools → TTS → output."""
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    tools = (
        ToolInvocationProcessor(tool_authorizer, tool_gateway)
        if tool_authorizer is not None and tool_gateway is not None
        else None
    )
    stages: tuple[Processor | None, ...] = (
        STTProcessor(recognizer),
        privacy_processor,
        LLMGenerationProcessor(model),
        tools,
        TTSProcessor(synthesizer),
        AudioOutputProcessor(output),
    )
    return Pipeline(tuple(stage for stage in stages if stage is not None))
