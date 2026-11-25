"""Opt-in acceptance path against live OpenAI STT, LLM, and TTS APIs."""

import asyncio
import os
from pathlib import Path
import wave

import pytest

from runtime.adapters.openai.llm import OpenAILanguageModel
from runtime.adapters.openai.stt import OpenAISpeechRecognizer
from runtime.adapters.openai.tts import OpenAISpeechSynthesizer
from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.generation import LLMGenerationProcessor
from runtime.processors.output import AudioOutputProcessor
from runtime.processors.stt import STTProcessor
from runtime.processors.tts import TTSProcessor


@pytest.mark.skipif(
    not all(
        os.getenv(name)
        for name in (
            "OPENAI_API_KEY",
            "KEGRYN_ACCEPTANCE_WAV",
            "KEGRYN_OPENAI_LLM_MODEL",
            "KEGRYN_OPENAI_TTS_MODEL",
        )
    ),
    reason="live provider acceptance requires API key, WAV fixture, and model names",
)
def test_live_audio_stt_llm_tts_pipeline() -> None:
    async def scenario() -> None:
        wav_path = Path(os.environ["KEGRYN_ACCEPTANCE_WAV"]).expanduser()
        with wave.open(str(wav_path), "rb") as recording:
            if recording.getsampwidth() != 2:
                raise AssertionError("acceptance WAV must contain PCM16 audio")
            sample_rate = recording.getframerate()
            channels = recording.getnchannels()
            audio = recording.readframes(recording.getnframes())
        if sample_rate not in (8000, 16000, 24000, 48000):
            raise AssertionError("acceptance WAV has an unsupported sample rate")
        if channels not in (1, 2) or not audio:
            raise AssertionError("acceptance WAV must contain mono or stereo PCM16 audio")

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
        context = PipelineContext(session_id="live-acceptance", agent_id="live-agent")
        try:
            await pipeline.process(
                AudioFrame(
                    session_id=context.session_id,
                    sequence=0,
                    data=audio,
                    sample_rate=sample_rate,
                    channels=channels,
                ),
                context,
            )
            await pipeline.process(
                ControlFrame(
                    session_id=context.session_id,
                    sequence=1,
                    action="user_turn_ended",
                ),
                context,
            )
            assert delivered, "live TTS returned no audio frames"
            assert all(frame.data for frame in delivered)
            assert all(frame.sample_rate == 24000 for frame in delivered)
        finally:
            await pipeline.close()

    asyncio.run(scenario())