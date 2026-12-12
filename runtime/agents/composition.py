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
from ..pipeline.voice import build_voice_pipeline
from ..privacy.processor import PIIAnonymizationProcessor
from ..processors.contracts import AudioOutput, ToolDefinition
from .agent import Agent
from .config import AgentConfig

# The resolver must enforce organization ownership and provider purpose.
CredentialResolver = Callable[[str, str, str], Awaitable[str]]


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
    ):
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
        if (
            config.stt.provider not in ("deepgram", "assemblyai")
            or config.llm.provider not in ("openai", "gemini")
            or config.tts.provider not in ("openai", "deepgram")
        ):
            raise ValueError("unsupported streaming provider combination")
        if not all(ref.model and ref.credential_ref for ref in refs):
            raise ValueError("model and credential reference required")
        keys = [
            await self._resolver(organization_id, ref.provider, ref.credential_ref) for ref in refs
        ]
        if not all(keys):
            raise ValueError("provider credential unavailable")
        if config.stt.provider == "deepgram":
            recognizer = DeepgramSpeechRecognizer(
                DeepgramConfig(api_key=keys[0], model=config.stt.model)
            )
        else:
            recognizer = AssemblyAISpeechRecognizer(
                AssemblyAIConfig(api_key=keys[0], speech_model=config.stt.model)
            )
        if config.llm.provider == "openai":
            model = OpenAILanguageModel(
                keys[1], model=config.llm.model, instructions=config.instructions
            )
        else:
            model = GeminiLanguageModel(
                GeminiConfig(api_key=keys[1], model=config.llm.model),
                system_instruction=config.instructions,
            )
        try:
            if config.tts.provider == "openai":
                synthesizer = OpenAISpeechSynthesizer(keys[2], model=config.tts.model)
            else:
                synthesizer = DeepgramSpeechSynthesizer(
                    DeepgramConfig(api_key=keys[2]), voice=config.tts.model
                )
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
