"""Deepgram Live WebSocket speech recognition adapter."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator

from websockets.asyncio.client import connect
from websockets.exceptions import WebSocketException

from ..common import ProviderError
from ..events import TranscriptEvent
from .client import DeepgramConfig


class DeepgramSpeechRecognizer:
    """Stream PCM audio to Deepgram and emit interim/final transcript events."""

    def __init__(self, config: DeepgramConfig) -> None:
        self._config = config

    async def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        """Consume an async PCM stream and yield recognition events."""
        url = self._config.transcription_url(
            sample_rate=sample_rate,
            channels=channels,
        )
        try:
            async with connect(
                url,
                additional_headers={"Authorization": f"Token {self._config.api_key}"},
                open_timeout=self._config.timeout,
                close_timeout=5,
                max_size=None,
            ) as websocket:
                async def send_audio() -> None:
                    async for chunk in audio:
                        if chunk:
                            await websocket.send(chunk)
                    await websocket.send(json.dumps({"type": "CloseStream"}))

                sender = asyncio.create_task(send_audio())
                try:
                    async for message in websocket:
                        if not isinstance(message, str):
                            continue
                        payload = json.loads(message)
                        if payload.get("type") == "Error":
                            raise ProviderError("Deepgram rejected the audio stream")
                        channel = payload.get("channel", {})
                        alternatives = channel.get("alternatives", [])
                        if not alternatives:
                            continue
                        transcript = alternatives[0].get("transcript", "")
                        if not isinstance(transcript, str) or not transcript:
                            continue
                        metadata = payload.get("metadata", {})
                        is_final = bool(payload.get("is_final", False))
                        speech_final = bool(payload.get("speech_final", False))
                        yield TranscriptEvent(
                            text=transcript,
                            is_final=is_final,
                            speech_final=speech_final,
                        )
                        if speech_final and sender.done():
                            break
                finally:
                    if not sender.done():
                        sender.cancel()
                    await asyncio.gather(sender, return_exceptions=True)
        except (WebSocketException, OSError, json.JSONDecodeError) as error:
            raise ProviderError("Deepgram streaming transcription failed") from error

    async def transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int,
    ) -> str:
        """Transcribe a complete audio buffer using the streaming endpoint."""
        async def audio_chunks() -> AsyncIterator[bytes]:
            yield audio

        final_text = ""
        async for event in self.stream_transcribe(
            audio_chunks(),
            sample_rate=sample_rate,
            channels=channels,
        ):
            if event.is_final:
                final_text = f"{final_text} {event.text}".strip()
        return final_text

