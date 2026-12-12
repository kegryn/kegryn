"""Compose approved model references using existing streaming adapters."""

from collections.abc import Awaitable, Callable

from kegryn.runtime import runtime_pb2

from ..adapters.assemblyai.client import AssemblyAIConfig
from ..adapters.assemblyai.stt import AssemblyAISpeechRecognizer
from ..adapters.deepgram.client import DeepgramConfig
from ..adapters.deepgram.stt import DeepgramSpeechRecognizer
from ..adapters.deepgram.tts import DeepgramSpeechSynthesizer
from ..adapters.gemini.client import GeminiConfig
from ..adapters.gemini.llm import GeminiLanguageModel
from ..adapters.openai.llm import OpenAILanguageModel
from ..adapters.openai.tts import OpenAISpeechSynthesizer
from ..bridge.client import ControlPlaneClient
from ..pipeline.pipeline import Pipeline
from ..pipeline.voice import build_voice_pipeline
from ..privacy.processor import PIIAnonymizationProcessor
from ..processors.contracts import (
    AudioOutput,
    SpeechSynthesizer,
    StreamingSpeechRecognizer,
    ToolDefinition,
)
from .agent import Agent
from .config import AgentConfig

# The resolver must enforce organization ownership and provider purpose.
CredentialResolver = Callable[[str, str, str], Awaitable[str]]


# Each role has its own allowlist and constructor signature.
_STT: dict[str, Callable[[str, str], StreamingSpeechRecognizer]] = {
    "deepgram": lambda key, model: DeepgramSpeechRecognizer(
        DeepgramConfig(api_key=key, model=model)
    ),
    "assemblyai": lambda key, model: AssemblyAISpeechRecognizer(
        AssemblyAIConfig(api_key=key, speech_model=model)
    ),
}
_LLM: dict[str, Callable[[str, str, str], OpenAILanguageModel | GeminiLanguageModel]] = {
    "openai": lambda key, model, instructions: OpenAILanguageModel(
        key, model=model, instructions=instructions
    ),
    "gemini": lambda key, model, instructions: GeminiLanguageModel(
        GeminiConfig(api_key=key, model=model), system_instruction=instructions
    ),
}
_TTS: dict[str, Callable[[str, str], SpeechSynthesizer]] = {
    "openai": lambda key, model: OpenAISpeechSynthesizer(key, model=model),
    "deepgram": lambda key, model: DeepgramSpeechSynthesizer(
        DeepgramConfig(api_key=key), voice=model
    ),
}


class AgentComposer:
    def __init__(
        self,
        resolver: CredentialResolver,
        output: AudioOutput,
        privacy: PIIAnonymizationProcessor,
        control: ControlPlaneClient | None = None,
    ) -> None:
        self._resolver = resolver
        self._output = output
        self._privacy = privacy
        self._control = control

    async def compose(
        self,
        organization_id: str,
        version_id: str,
        config: runtime_pb2.AgentConfiguration,
    ) -> tuple[Agent, Pipeline]:
        control = self._control if config.allow_call_status else None
        if config.allow_call_status and control is None:
            raise RuntimeError("tool gateway unavailable")
        tools = (
            (
                ToolDefinition(
                    "call_status",
                    "Read current call state",
                    "read",
                    {"type": "object", "properties": {}, "additionalProperties": False},
                ),
            )
            if control
            else ()
        )
        refs = (config.stt, config.llm, config.tts)
        stt = _STT.get(config.stt.provider)
        llm = _LLM.get(config.llm.provider)
        tts = _TTS.get(config.tts.provider)
        if stt is None or llm is None or tts is None:
            raise ValueError("unsupported streaming provider combination")
        if not all(ref.model and ref.credential_ref for ref in refs):
            raise ValueError("model and credential reference required")
        keys = [
            await self._resolver(organization_id, ref.provider, ref.credential_ref) for ref in refs
        ]
        if not all(keys):
            raise ValueError("provider credential unavailable")
        stt_key, llm_key, tts_key = keys
        recognizer = stt(stt_key, config.stt.model)
        model = llm(llm_key, config.llm.model, config.instructions)
        try:
            synthesizer = tts(tts_key, config.tts.model)
        except Exception:
            await model.close()
            raise
        try:
            pipeline = build_voice_pipeline(
                recognizer,
                model,
                synthesizer,
                self._output,
                privacy_processor=self._privacy,
                tool_authorizer=control,
                tool_gateway=control,
            )
        except Exception:
            await model.close()
            close = getattr(synthesizer, "close", None)
            if close is not None:
                await close()
            raise
        return Agent(AgentConfig(version_id, version_id, config.instructions, tools)), pipeline
