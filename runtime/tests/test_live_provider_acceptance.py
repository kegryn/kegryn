"""Opt-in live audio acceptance across VAD, STT, LLM, TTS, and runtime ingress."""

import asyncio
import os
import wave
from array import array
from pathlib import Path

import pytest

from runtime.adapters.openai.llm import OpenAILanguageModel
from runtime.adapters.openai.stt import OpenAISpeechRecognizer
from runtime.adapters.openai.tts import OpenAISpeechSynthesizer
from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.audio.formats import AudioFormat, SampleFormat
from runtime.audio.input import AudioInput
from runtime.audio.streaming import StreamingAudioProcessor
from runtime.audio.vad import SileroVAD
from runtime.frames.audio import AudioFrame
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.generation import LLMGenerationProcessor
from runtime.processors.output import AudioOutputProcessor
from runtime.processors.stt import STTProcessor
from runtime.processors.tts import TTSProcessor
from runtime.runtime import Runtime
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


@pytest.mark.skipif(
    not all(
        os.getenv(name)
        for name in (
            "OPENAI_API_KEY",
            "KEGRYN_ACCEPTANCE_WAV",
            "KEGRYN_SILERO_MODEL",
            "KEGRYN_OPENAI_LLM_MODEL",
            "KEGRYN_OPENAI_TTS_MODEL",
        )
    ),
    reason="live acceptance requires provider credentials, a speech WAV, and Silero model",
)
def test_live_audio_vad_stt_llm_tts_runtime_path() -> None:
    async def scenario() -> None:
        wav_path = Path(os.environ["KEGRYN_ACCEPTANCE_WAV"]).expanduser()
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

        api_key = os.environ["OPENAI_API_KEY"]
        recognizer = OpenAISpeechRecognizer(api_key)
        model = OpenAILanguageModel(
            api_key, model=os.environ["KEGRYN_OPENAI_LLM_MODEL"]
        )
        synthesizer = OpenAISpeechSynthesizer(
            api_key, model=os.environ["KEGRYN_OPENAI_TTS_MODEL"]
        )
        delivered: list[AudioFrame] = []

        async def output(frame: AudioFrame) -> None:
            delivered.append(frame)

        pipeline = Pipeline(
            (
                STTProcessor(recognizer),
                LLMGenerationProcessor(model),
                TTSProcessor(synthesizer),
                AudioOutputProcessor(output),
            )
        )
        audio_processor = StreamingAudioProcessor(
            SileroVAD(os.environ["KEGRYN_SILERO_MODEL"]),
            source_format=AudioFormat(16000, 1, SampleFormat.PCM_S16LE),
        )
        audio_input = AudioInput(audio_processor)
        runtime = Runtime(WorkerPool((Worker("live-acceptance-worker"),)))
        runtime.attach_audio_input(audio_input)
        agent = Agent(
            AgentConfig(agent_id="live-agent", name="Live acceptance agent")
        )
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("live-acceptance", agent.agent_id)
        try:
            chunk_size = 3200
            for offset in range(0, len(audio), chunk_size):
                await audio_input.submit(
                    session.session_id, audio[offset : offset + chunk_size]
                )
            await asyncio.wait_for(audio_input.join(), timeout=180.0)
            assert delivered, "live TTS returned no audio frames"
            assert all(frame.data for frame in delivered)
            assert all(frame.sample_rate == 24000 for frame in delivered)
            assert runtime.metrics.counter("runtime_vad_windows_total").value > 0
            assert runtime.metrics.counter("runtime_vad_speech_windows_total").value > 0
            assert runtime.metrics.counter("runtime_audio_ingress_chunks_total").value > 0
        finally:
            await runtime.close()

    asyncio.run(scenario())