"""Canonical streaming voice pipeline composition."""

from ..processors.base import Processor
from ..processors.contracts import AudioOutput, LanguageModel, SpeechRecognizer, SpeechSynthesizer
from ..audio.streaming import StreamingAudioProcessor
from ..processors.generation import LLMGenerationProcessor
from ..processors.output import AudioOutputProcessor
from ..processors.stt import STTProcessor
from ..processors.tools import ToolAuthorizer, ToolGateway, ToolInvocationProcessor
from ..processors.tts import TTSProcessor
from ..processors.vad import VADProcessor
from .pipeline import Pipeline


def build_voice_pipeline(
    audio: StreamingAudioProcessor,
    recognizer: SpeechRecognizer,
    model: LanguageModel,
    synthesizer: SpeechSynthesizer,
    output: AudioOutput,
    *,
    tool_authorizer: ToolAuthorizer | None = None,
    tool_gateway: ToolGateway | None = None,
) -> Pipeline:
    """Compose VAD/turn detection, STT, LLM, TTS, and audio output stages.

    Provider clients are injected through async protocols. The pipeline remains
    independent of vendor SDKs and can be tested with deterministic fakes.
    """
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    processors: list[Processor] = [
        VADProcessor(audio),
        STTProcessor(recognizer),
        LLMGenerationProcessor(model),
    ]
    if tool_authorizer is not None and tool_gateway is not None:
        processors.append(ToolInvocationProcessor(tool_authorizer, tool_gateway))
    processors.extend((TTSProcessor(synthesizer), AudioOutputProcessor(output)))
    return Pipeline(processors)
