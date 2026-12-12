"""Compose approved model references using existing streaming adapters."""

from collections.abc import Awaitable, Callable, Mapping
from contextlib import AsyncExitStack
from dataclasses import dataclass
from types import MappingProxyType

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
    LanguageModel,
    SpeechSynthesizer,
    StreamingSpeechRecognizer,
    ToolDefinition,
)
from .agent import Agent
from .config import AgentConfig

# The resolver must enforce organization ownership and provider purpose.
CredentialResolver = Callable[[str, str, str], Awaitable[str]]


@dataclass(frozen=True, slots=True)
class ProviderRegistry:
    """Only trusted application code supplies constructors for approved roles."""

    stt: Mapping[str, Callable[[str, str], StreamingSpeechRecognizer]]
    llm: Mapping[str, Callable[[str, str, str], LanguageModel]]
    tts: Mapping[str, Callable[[str, str], SpeechSynthesizer]]


DEFAULT_PROVIDERS = ProviderRegistry(
    stt=MappingProxyType(
        {
            "deepgram": lambda key, model: DeepgramSpeechRecognizer(
                DeepgramConfig(api_key=key, model=model)
            ),
            "assemblyai": lambda key, model: AssemblyAISpeechRecognizer(
                AssemblyAIConfig(api_key=key, speech_model=model)
            ),
        }
    ),
    llm=MappingProxyType(
        {
            "openai": lambda key, model, instructions: OpenAILanguageModel(
                key, model=model, instructions=instructions
            ),
            "gemini": lambda key, model, instructions: GeminiLanguageModel(
                GeminiConfig(api_key=key, model=model), system_instruction=instructions
            ),
        }
    ),
    tts=MappingProxyType(
        {
            "openai": lambda key, model: OpenAISpeechSynthesizer(key, model=model),
            "deepgram": lambda key, model: DeepgramSpeechSynthesizer(
                DeepgramConfig(api_key=key), voice=model
            ),
        }
    ),
)


class AgentComposer:
    def __init__(
        self,
        resolver: CredentialResolver,
        output: AudioOutput,
        privacy: PIIAnonymizationProcessor,
        control: ControlPlaneClient | None = None,
        *,
        providers: ProviderRegistry = DEFAULT_PROVIDERS,
    ) -> None:
        self._providers = providers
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
        stt = self._providers.stt.get(config.stt.provider)
        llm = self._providers.llm.get(config.llm.provider)
        tts = self._providers.tts.get(config.tts.provider)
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
        async with AsyncExitStack() as cleanup:

            def track(provider: object) -> None:
                close = getattr(provider, "close", None)
                if close is not None:
                    cleanup.push_async_callback(close)

            recognizer = stt(stt_key, config.stt.model)
            track(recognizer)
            model = llm(llm_key, config.llm.model, config.instructions)
            track(model)
            synthesizer = tts(tts_key, config.tts.model)
            track(synthesizer)
            pipeline = build_voice_pipeline(
                recognizer,
                model,
                synthesizer,
                self._output,
                privacy_processor=self._privacy,
                tool_authorizer=control,
                tool_gateway=control,
            )
            agent = Agent(AgentConfig(version_id, version_id, config.instructions, tools))
            cleanup.pop_all()
            return agent, pipeline
