"""OpenAI buffered speech-to-text adapter for completed PCM recordings."""

from __future__ import annotations

import io
import wave
from collections.abc import AsyncIterator

import httpx

from ..common import ProviderError, iter_sse, raise_for_provider_error
from ..events import TranscriptEvent
from .client import create_client


class OpenAISpeechRecognizer:
    """Transcribe a completed recording and collect its streamed transcript response.

    OpenAI's transcription endpoint accepts a completed audio file. Although
    transcript events are streamed back, incoming audio is uploaded as one
    bounded recording. This adapter intentionally implements the buffered
    SpeechRecognizer contract, not StreamingSpeechRecognizer.
    """

    _MAX_AUDIO_BYTES = 25 * 1024 * 1024

    def __init__(
        self,
        api_key: str,
        *,
        model: str = "gpt-transcribe",
        timeout: float = 60.0,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        if not model.strip():
            raise ValueError("OpenAI transcription model must not be empty")
        self._model = model
        self._client = client or create_client(api_key, timeout=timeout)
        self._owns_client = client is None

    @staticmethod
    def _wav_bytes(audio: bytes, sample_rate: int, channels: int) -> bytes:
        """Wrap raw signed PCM16 audio in a WAV container."""
        if sample_rate <= 0 or channels <= 0:
            raise ValueError("sample_rate and channels must be positive")
        if not audio or len(audio) % (2 * channels):
            raise ValueError("audio must contain complete PCM16 frames")
        output = io.BytesIO()
        with wave.open(output, "wb") as wav_file:
            wav_file.setnchannels(channels)
            wav_file.setsampwidth(2)
            wav_file.setframerate(sample_rate)
            wav_file.writeframes(audio)
        return output.getvalue()

    async def _stream_transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        """Stream transcript events for one completed recording upload."""
        if len(audio) > self._MAX_AUDIO_BYTES:
            raise ValueError("audio exceeds OpenAI's 25 MB upload limit")
        wav_data = self._wav_bytes(audio, sample_rate, channels)
        try:
            async with self._client.stream(
                "POST",
                "/audio/transcriptions",
                data={"model": self._model, "stream": "true"},
                files={"file": ("audio.wav", wav_data, "audio/wav")},
            ) as response:
                raise_for_provider_error(response)
                async for event in iter_sse(response):
                    event_type = event.get("type")
                    if event_type == "transcript.text.delta":
                        delta = event.get("delta")
                        if isinstance(delta, str) and delta:
                            yield TranscriptEvent(delta, is_final=False)
                    elif event_type == "transcript.text.done":
                        transcript = event.get("text", "")
                        if isinstance(transcript, str):
                            yield TranscriptEvent(
                                transcript,
                                is_final=True,
                                speech_final=True,
                            )
                    elif event_type == "error":
                        raise ProviderError("OpenAI transcription failed")
        except httpx.HTTPError as error:
            raise ProviderError("OpenAI transcription request failed") from error

    async def transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int,
    ) -> str:
        """Return the final transcript for a completed audio recording."""
        transcript = ""
        async for event in self._stream_transcribe(
            audio,
            sample_rate=sample_rate,
            channels=channels,
        ):
            if event.is_final:
                transcript = event.text
        return transcript

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
