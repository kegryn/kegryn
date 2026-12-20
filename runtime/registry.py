"""Trusted streaming adapters shared by provisioning and voice execution."""

from collections.abc import Mapping
from types import MappingProxyType

from .providers import Provider, assemblyai, deepgram, gemini, openai

ProviderRegistry = Mapping[str, Provider]
SUPPORTED_PROVIDERS: ProviderRegistry = MappingProxyType(
    {
        "assemblyai": assemblyai.provider,
        "deepgram": deepgram.provider,
        "gemini": gemini.provider,
        "openai": openai.provider,
    }
)
