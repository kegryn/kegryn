"""Private voice worker dependencies and mounted BYOM credentials."""

import asyncio
import json
import os
from contextlib import AsyncExitStack
from pathlib import Path

from .agent import AgentComposer
from .audio.codecs import AudioFormat
from .audio.streaming import AudioInput, StreamingAudioProcessor
from .audio.vad import SileroVAD, SpeechConfig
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


def telephony_audio(metrics: MetricRegistry | None = None) -> StreamingAudioProcessor:
    """PCMU arrives at 8 kHz. Convert only when STT requires 16 kHz."""
    vad = SileroVAD(
        os.environ["SILERO_VAD_MODEL"],
        metrics=metrics,
        threshold=float(os.getenv("RUNTIME_VAD_THRESHOLD", "0.5")),
        max_concurrency=int(os.getenv("RUNTIME_VAD_CONCURRENCY", "4")),
    )
    return StreamingAudioProcessor(
        vad,
        metrics=metrics,
        source_format=AudioFormat(8000),
        target_sample_rate=int(os.getenv("RUNTIME_INPUT_RATE", "8000")),
        quality=os.getenv("RUNTIME_SOXR_QUALITY", "QQ"),
    )


def build(
    control: ControlPlaneClient, stack: AsyncExitStack, metrics: MetricRegistry
) -> tuple[Runtime, AgentComposer, AudioInput]:
    runtime = Runtime(metrics=metrics, tracer=PipelineTracer())
    speech = SpeechConfig(
        min_speech_ms=int(os.getenv("RUNTIME_VAD_MIN_SPEECH_MS", "96")),
        barge_in_ms=int(os.getenv("RUNTIME_VAD_BARGE_IN_MS", "160")),
        pre_roll_ms=int(os.getenv("RUNTIME_VAD_PRE_ROLL_MS", "160")),
        min_silence_ms=int(os.getenv("RUNTIME_VAD_MIN_SILENCE_MS", "320")),
        max_silence_ms=int(os.getenv("RUNTIME_VAD_MAX_SILENCE_MS", "512")),
    )
    source = AudioInput(telephony_audio(metrics), speech=speech)
    runtime.attach_audio_input(source)
    workers = int(os.getenv("RUNTIME_PRIVACY_CONCURRENCY", "2"))
    if not 1 <= workers <= 8:
        raise ValueError("Presidio concurrency must be between 1 and 8")
    config = PrivacyConfig()
    pairs = [(PresidioAnalyzer(config), PresidioAnonymizer(config)) for _ in range(workers)]
    privacy = PIIAnonymizationProcessor(
        *pairs[0], *pairs[1:], timeout_ms=int(os.getenv("RUNTIME_PRIVACY_TIMEOUT_MS", "500"))
    )
    stack.push_async_callback(privacy.shutdown)
    return runtime, AgentComposer(resolve, unbound, privacy, control), source
