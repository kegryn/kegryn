"""Compose approved model references using existing streaming adapters."""

from collections.abc import Awaitable, Callable

from kegryn.runtime import runtime_pb2

from ..adapters.deepgram.client import DeepgramConfig
from ..adapters.deepgram.stt import DeepgramSpeechRecognizer
from ..adapters.openai.llm import OpenAILanguageModel
from ..adapters.openai.tts import OpenAISpeechSynthesizer
from ..pipeline.voice import build_voice_pipeline
from ..privacy.processor import PIIAnonymizationProcessor
from ..processors.contracts import AudioOutput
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
    ) -> None:
        self._resolver = resolver
        self._output = output
        self._privacy = privacy

    async def compose(
        self, organization_id: str, version_id: str,
        config: runtime_pb2.AgentConfiguration,
    ):
        refs = (config.stt, config.llm, config.tts)
        if tuple(ref.provider for ref in refs) != ("deepgram", "openai", "openai"):
            raise ValueError("unsupported streaming provider combination")
        if not all(ref.model and ref.credential_ref for ref in refs):
            raise ValueError("model and credential reference required")
        keys = [
            await self._resolver(organization_id, ref.provider, ref.credential_ref)
            for ref in refs
        ]
        if not all(keys):
            raise ValueError("provider credential unavailable")
        recognizer = DeepgramSpeechRecognizer(
            DeepgramConfig(api_key=keys[0], model=config.stt.model)
        )
        model = OpenAILanguageModel(
            keys[1], model=config.llm.model, instructions=config.instructions
        )
        try:
            synthesizer = OpenAISpeechSynthesizer(keys[2], model=config.tts.model)
        except Exception:
            await model.close()
            raise
        try:
            pipeline = build_voice_pipeline(
                recognizer, model, synthesizer, self._output,
                privacy_processor=self._privacy,
            )
        except Exception:
            await model.close()
            await synthesizer.close()
            raise
        return Agent(AgentConfig(version_id, version_id, config.instructions)), pipeline
