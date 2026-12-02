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
    """Compose streaming STT and downstream voice stages for normalized audio and turn events.

    Audio chunks are forwarded to the STT provider as they arrive; transcript
    finalization is synchronized with the ordered turn-end control. Audio
    decoding, normalization, VAD, and turn coordination belong to
    AudioIngress. This pipeline consumes its normalized AudioFrame and
    ControlFrame events; it must not run a second audio processor or VAD pass.

    When configured, transcript privacy runs after STT and before LLM
    generation so downstream model and tool execution receive sanitized text.
    Provider clients and the privacy processor are injected through explicit
    boundaries; the pipeline remains independent of vendor SDKs.
    """
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    processors: list[Processor] = [STTProcessor(recognizer)]
    if privacy_processor is not None:
        processors.append(privacy_processor)
    processors.append(LLMGenerationProcessor(model))

    if tool_authorizer is not None and tool_gateway is not None:
        processors.append(ToolInvocationProcessor(tool_authorizer, tool_gateway))
    processors.extend((TTSProcessor(synthesizer), AudioOutputProcessor(output)))
    return Pipeline(processors)
