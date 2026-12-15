"""Private voice worker dependencies and mounted BYOM credentials."""

import asyncio
import json
import os
from contextlib import AsyncExitStack
from pathlib import Path

from .agent import AgentComposer
from .audio.codecs import AudioFormat
from .audio.streaming import AudioInput, StreamingAudioProcessor
from .audio.vad import SileroVAD
from .bridge.client import ControlPlaneClient
from .pipeline.contracts import AudioFrame
from .privacy.analyzer import PresidioAnalyzer
from .privacy.anonymizer import PresidioAnonymizer
from .privacy.config import PrivacyConfig
from .privacy.processor import PIIAnonymizationProcessor
from .runtime import Runtime
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import PipelineTracer


async def resolve(org: str, provider: str, ref: str) -> str:
    path = Path("/run/secrets/runtime-providers.json")
    credentials = json.loads(await asyncio.to_thread(path.read_bytes))
    key = credentials[org][provider][ref]
    if not isinstance(key, str) or not key.strip():
        raise ValueError("invalid provider key")
    return key


async def unbound(frame: AudioFrame) -> None:
    raise RuntimeError("unbound media output")


def telephony_audio() -> StreamingAudioProcessor:
    """PCMU arrives at 8 kHz. Convert only when STT requires 16 kHz."""
    rate = int(os.getenv("RUNTIME_INPUT_RATE", "8000"))
    quality = os.getenv("RUNTIME_SOXR_QUALITY", "HQ")
    if rate not in (8000, 16000):
        raise ValueError("target_sample_rate must be 8000 or 16000")
    if quality not in {"QQ", "LQ", "MQ", "HQ", "VHQ"}:
        raise ValueError("invalid soxr resampling quality")
    vad = SileroVAD(
        os.environ["SILERO_VAD_MODEL"],
        max_concurrency=int(os.getenv("RUNTIME_VAD_CONCURRENCY", "4")),
    )
    return StreamingAudioProcessor(
        vad,
        source_format=AudioFormat(8000),
        target_sample_rate=rate,
        quality=quality,
    )


def build(
    control: ControlPlaneClient, stack: AsyncExitStack, metrics: MetricRegistry
) -> tuple[Runtime, AgentComposer, AudioInput]:
    workers = int(os.getenv("RUNTIME_PRIVACY_CONCURRENCY", "2"))
    if not 1 <= workers <= 8:
        raise ValueError("Presidio concurrency must be between 1 and 8")
    config = PrivacyConfig()
    pairs = [(PresidioAnalyzer(config), PresidioAnonymizer(config)) for _ in range(workers)]
    privacy = PIIAnonymizationProcessor(*pairs[0], *pairs[1:])
    stack.push_async_callback(privacy.shutdown)

    runtime = Runtime(metrics=metrics, tracer=PipelineTracer())
    processor = telephony_audio()
    attached = False

    async def close_audio_if_unattached() -> None:
        if not attached:
            await processor.close()

    stack.push_async_callback(close_audio_if_unattached)
    source = AudioInput(processor)
    runtime.attach_audio_input(source)
    attached = True
    stack.push_async_callback(runtime.close)
    return runtime, AgentComposer(resolve, unbound, privacy, control), source
