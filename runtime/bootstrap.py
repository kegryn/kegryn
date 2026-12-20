"""Private voice worker dependencies and mounted BYOM credentials."""

import asyncio
import json
from contextlib import AsyncExitStack
from pathlib import Path

from .agents.composer import AgentComposer
from .audio.codecs import TELEPHONY_RATE, AudioFormat
from .audio.streaming import StreamingAudioProcessor
from .audio.vad import SileroVAD
from .bridge.client import ControlPlaneClient
from .config import WorkerConfig
from .frames.audio import AudioFrame
from .privacy.analyzer import PresidioAnalyzer
from .privacy.anonymizer import PresidioAnonymizer
from .privacy.config import PrivacyConfig
from .privacy.processor import PIIAnonymizationProcessor
from .runtime import Runtime
from .telemetry.metrics import MetricRegistry
from .telemetry.tracing import PipelineTracer
from .telemetry.usage import load_rates
from .transports.input import AudioInput


async def resolve(org: str, provider: str, ref: str) -> str:
    path = Path("/run/secrets/runtime-providers.json")
    credentials = json.loads(await asyncio.to_thread(path.read_bytes))
    key = credentials[org][provider][ref]
    if not isinstance(key, str) or not key.strip():
        raise ValueError("invalid provider key")
    return key


async def unbound(frame: AudioFrame) -> None:
    raise RuntimeError("unbound media output")


def telephony_audio(
    settings: WorkerConfig, metrics: MetricRegistry | None = None
) -> StreamingAudioProcessor:
    """PCMU arrives at 8 kHz. Convert only when STT requires 16 kHz."""
    vad = SileroVAD(
        settings.model_path,
        metrics=metrics,
        threshold=settings.vad_threshold,
        max_concurrency=settings.vad_concurrency,
    )
    return StreamingAudioProcessor(
        vad,
        metrics=metrics,
        source_format=AudioFormat(TELEPHONY_RATE),
        target_sample_rate=settings.input_rate,
        quality=settings.soxr_quality,
    )


def build(
    control: ControlPlaneClient,
    stack: AsyncExitStack,
    metrics: MetricRegistry,
    settings: WorkerConfig,
) -> tuple[Runtime, AgentComposer, AudioInput]:
    runtime = Runtime(metrics=metrics, tracer=PipelineTracer())
    source = AudioInput(telephony_audio(settings, metrics), speech=settings.speech)
    runtime.attach_audio_input(source)
    config = PrivacyConfig()
    pairs = [
        (PresidioAnalyzer(config), PresidioAnonymizer(config))
        for _ in range(settings.privacy_concurrency)
    ]
    privacy = PIIAnonymizationProcessor(
        *pairs[0], *pairs[1:], timeout_ms=settings.privacy_timeout_ms, metrics=metrics
    )
    stack.push_async_callback(privacy.shutdown)
    return (
        runtime,
        AgentComposer(resolve, unbound, privacy, control, rates=load_rates(), prewarm=True),
        source,
    )
