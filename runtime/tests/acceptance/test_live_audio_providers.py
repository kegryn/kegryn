"""Opt-in acceptance test for real audio and BYOM provider integrations.

Set the KEGRYN_ACCEPTANCE_* variables described in tests/acceptance/README.md
and run this module explicitly to exercise live provider APIs.
"""

from __future__ import annotations

import asyncio
import os
import wave
from pathlib import Path

import pytest

from runtime.adapters.cartesia.client import CartesiaConfig
from runtime.adapters.cartesia.tts import CartesiaSpeechSynthesizer
from runtime.adapters.deepgram.client import DeepgramConfig
from runtime.adapters.deepgram.stt import DeepgramSpeechRecognizer
from runtime.adapters.openai.llm import OpenAILanguageModel


def _required(name: str) -> str:
    value = os.environ.get(name, "").strip()
    if not value:
        pytest.skip(f"{name} is required for live provider acceptance")
    return value


def _read_pcm_wave(path: Path) -> tuple[bytes, int, int]:
    with wave.open(str(path), "rb") as source:
        if source.getcomptype() != "NONE" or source.getsampwidth() != 2:
            pytest.fail("acceptance audio must be uncompressed 16-bit PCM WAV")
        channels = source.getnchannels()
        sample_rate = source.getframerate()
        frames = source.readframes(source.getnframes())
    if not frames or channels not in (1, 2):
        pytest.fail("acceptance WAV must contain mono or stereo audio")
    return frames, sample_rate, channels


def test_live_audio_stt_llm_and_tts_round_trip() -> None:
    audio_path = Path(_required("KEGRYN_ACCEPTANCE_AUDIO_WAV"))
    if not audio_path.is_file():
        pytest.fail(f"acceptance audio file does not exist: {audio_path}")

    pcm, sample_rate, channels = _read_pcm_wave(audio_path)
    transcript_expected = os.environ.get(
        "KEGRYN_ACCEPTANCE_EXPECTED_TRANSCRIPT", ""
    ).strip().lower()

    async def scenario() -> None:
        recognizer = DeepgramSpeechRecognizer(
            DeepgramConfig(api_key=_required("DEEPGRAM_API_KEY"))
        )
        model = OpenAILanguageModel(
            _required("OPENAI_API_KEY"),
            model=_required("KEGRYN_ACCEPTANCE_OPENAI_MODEL"),
            instructions="Answer the user in one short sentence.",
        )
        synthesizer = CartesiaSpeechSynthesizer(
            CartesiaConfig(api_key=_required("CARTESIA_API_KEY")),
            voice_id=_required("KEGRYN_ACCEPTANCE_CARTESIA_VOICE_ID"),
        )
        try:
            transcript = await recognizer.transcribe(
                pcm,
                sample_rate=sample_rate,
                channels=channels,
            )
            assert transcript.strip(), "live STT returned an empty transcript"
            if transcript_expected:
                assert transcript_expected in transcript.lower()

            deltas: list[str] = []
            async for event in model.stream_generate(
                f"Respond briefly to this spoken request: {transcript}",
                session_id="acceptance-live-provider",
                agent_id="acceptance-agent",
            ):
                from runtime.processors.contracts import TextDelta

                if isinstance(event, TextDelta) and event.text:
                    deltas.append(event.text)
            response_text = "".join(deltas).strip()
            assert response_text, "live LLM returned no assistant text"

            audio_chunks = [
                frame.data
                async for frame in synthesizer.stream_synthesize(
                    response_text,
                    session_id="acceptance-live-provider",
                    sequence=0,
                )
            ]
            assert audio_chunks, "live TTS returned no audio chunks"
            assert sum(map(len, audio_chunks)) > 0
        finally:
            await model.close()

    asyncio.run(scenario())
