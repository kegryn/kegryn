"""Private voice worker dependencies and mounted BYOM credentials."""

import asyncio
import json
import os
from pathlib import Path

from .agents.composition import AgentComposer
from .audio.formats import AudioFormat
from .audio.input import AudioInput
from .audio.streaming import StreamingAudioProcessor
from .audio.vad import SileroVAD
from .bridge.client import ControlPlaneClient
from .frames.audio import AudioFrame
from .privacy.analyzer import PresidioAnalyzer
from .privacy.anonymizer import PresidioAnonymizer
from .privacy.config import PrivacyConfig
from .privacy.processor import PIIAnonymizationProcessor
from .runtime import Runtime


async def resolve(org: str, provider: str, ref: str) -> str:
    path = Path("/run/secrets/runtime-providers.json")
    credentials = json.loads(await asyncio.to_thread(path.read_bytes))
    key = credentials[org][provider][ref]
    if not isinstance(key, str) or not key.strip():
        raise ValueError("invalid provider key")
    return key


async def unbound(frame: AudioFrame) -> None:
    raise RuntimeError("unbound media output")


def build(control: ControlPlaneClient) -> tuple[Runtime, AgentComposer, AudioInput]:
    runtime = Runtime()
    vad = SileroVAD(os.environ["SILERO_VAD_MODEL"])
    source = AudioInput(StreamingAudioProcessor(vad, source_format=AudioFormat(8000)))
    runtime.attach_audio_input(source)
    config = PrivacyConfig()
    privacy = PIIAnonymizationProcessor(PresidioAnalyzer(config), PresidioAnonymizer(config))
    return runtime, AgentComposer(resolve, unbound, privacy, control), source
