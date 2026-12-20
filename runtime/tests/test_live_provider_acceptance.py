"""Opt-in live audio acceptance across the canonical runtime audio pipeline."""

import asyncio
import os
import wave
from array import array
from contextlib import AsyncExitStack
from pathlib import Path
from time import monotonic

import pytest
from runtime.agents.model import Agent, AgentConfig
from runtime.audio.codecs import AudioFormat, SampleFormat
from runtime.audio.streaming import StreamingAudioProcessor
from runtime.audio.vad import SileroVAD
from runtime.frames.audio import AudioFrame
from runtime.pipeline.pipeline import build_voice_pipeline
from runtime.privacy import (
    PIIAnonymizationProcessor,
    PresidioAnalyzer,
    PresidioAnonymizer,
    PrivacyConfig,
)
from runtime.providers.deepgram.client import DeepgramConfig
from runtime.providers.deepgram.stt import DeepgramSpeechRecognizer
from runtime.providers.openai.llm import OpenAILanguageModel
from runtime.providers.openai.tts import OpenAISpeechSynthesizer
from runtime.registry import SUPPORTED_PROVIDERS
from runtime.runtime import Runtime
from runtime.transports.input import AudioInput

REQUIRED = (
    "OPENAI_API_KEY",
    "DEEPGRAM_API_KEY",
    "KEGRYN_ACCEPTANCE_WAV",
    "KEGRYN_SILERO_MODEL",
    "KEGRYN_OPENAI_LLM_MODEL",
    "KEGRYN_OPENAI_TTS_MODEL",
)
MISSING = [name for name in REQUIRED if not os.getenv(name)]


@pytest.mark.skipif(bool(MISSING), reason="missing " + ", ".join(MISSING))
def test_live_audio_vad_stt_llm_tts_runtime_path() -> None:
    wav_path = Path(os.environ["KEGRYN_ACCEPTANCE_WAV"]).expanduser()

    async def scenario(stack: AsyncExitStack) -> None:
        with wave.open(str(wav_path), "rb") as recording:
            if recording.getsampwidth() != 2:
                raise AssertionError("acceptance WAV must contain PCM16 audio")
            if recording.getframerate() != 16000 or recording.getnchannels() != 1:
                raise AssertionError("acceptance WAV must be 16 kHz mono PCM16")
            audio = recording.readframes(recording.getnframes())
        if not audio or len(audio) % 2:
            raise AssertionError("acceptance WAV must contain complete PCM16 samples")
        trailing_samples = array("h")
        trailing_samples.frombytes(audio[-16000:])
        if len(trailing_samples) < 8000 or max(map(abs, trailing_samples)) > 500:
            raise AssertionError("acceptance WAV must end with at least 0.5 seconds of silence")

        chunk_size = 640  # 20 ms of mono PCM16 at 16 kHz
        speech_end = max(
            (i for i, sample in enumerate(array("h", audio)) if abs(sample) > 500),
            default=-1,
        )
        assert speech_end >= 0, "expected one audible utterance"
        final_packet = speech_end * 2 // chunk_size
        # Leave enough silence for the maximum endpoint and Silero hangover.
        audio = audio.ljust((final_packet + 51) * chunk_size, bytes(1))
        privacy_config = PrivacyConfig()
        privacy = PIIAnonymizationProcessor(
            PresidioAnalyzer(privacy_config), PresidioAnonymizer(privacy_config)
        )
        stack.push_async_callback(privacy.shutdown)
        api_key = os.environ["OPENAI_API_KEY"]
        recognizer = DeepgramSpeechRecognizer(
            DeepgramConfig(api_key=os.environ["DEEPGRAM_API_KEY"])
        )
        model = OpenAILanguageModel(api_key, model=os.environ["KEGRYN_OPENAI_LLM_MODEL"])
        synthesizer = OpenAISpeechSynthesizer(
            api_key,
            model=os.environ["KEGRYN_OPENAI_TTS_MODEL"],
        )
        first_audio = None

        async def output(frame: AudioFrame) -> None:
            nonlocal first_audio
            if first_audio is None and any(frame.data):
                first_audio = monotonic()
            assert frame.data and frame.sample_rate == 24000

        pipeline = build_voice_pipeline(
            recognizer, model, synthesizer, output, privacy_processor=privacy
        )
        audio_processor = StreamingAudioProcessor(
            SileroVAD(os.environ["KEGRYN_SILERO_MODEL"]),
            source_format=AudioFormat(16000, 1, SampleFormat.PCM_S16LE),
        )
        audio_input = AudioInput(audio_processor)
        runtime = Runtime()
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="live-agent", name="Live acceptance agent"))
        await runtime.register_agent(agent, pipeline)
        await stack.enter_async_context(runtime)
        session = await runtime.create_session("live-acceptance", agent.agent_id)
        start = monotonic()
        sent_at = None
        for index, offset in enumerate(range(0, len(audio), chunk_size)):
            await asyncio.sleep(max(0, start + index * 0.020 - monotonic()))
            if index == final_packet:
                sent_at = monotonic()
            await audio_input.submit(session.session_id, audio[offset : offset + chunk_size])
        await asyncio.wait_for(audio_input.join(), timeout=180.0)
        assert first_audio is not None, "live TTS returned no audible audio frames"
        assert sent_at is not None and first_audio >= sent_at, "expected one complete turn"
        print(f"live speech end to first TTS audio: {(first_audio - sent_at) * 1000:.1f} ms")
        assert runtime.metrics.counter("runtime_turn_starts_total").value == 1
        assert runtime.metrics.counter("runtime_audio_ingress_failures_total").value == 0
        assert runtime.metrics.counter("runtime_audio_discarded_chunks_total").value == 0
        assert runtime.metrics.counter("runtime_vad_windows_total").value > 0
        assert runtime.metrics.counter("runtime_vad_speech_windows_total").value > 0
        assert runtime.metrics.counter("runtime_audio_ingress_chunks_total").value > 0

    async def run() -> None:
        async with AsyncExitStack() as stack:
            await scenario(stack)

    asyncio.run(run())


@pytest.mark.parametrize("name", sorted(SUPPORTED_PROVIDERS))
def test_live_provider_verification(name: str) -> None:
    provider = SUPPORTED_PROVIDERS[name]
    prefix = f"KEGRYN_{name.upper()}"
    key = os.getenv(f"{name.upper()}_API_KEY")
    selections = tuple(
        (role, value)
        for role in provider.roles
        if (value := os.getenv(f"{prefix}_{role.upper()}_MODEL"))
    )
    if not key or not selections:
        pytest.skip("requires an explicit provider key and model selection")

    async def scenario():
        async with asyncio.timeout(30):
            await provider.verify(key, ())
            await provider.verify(key, selections)

    asyncio.run(scenario())
