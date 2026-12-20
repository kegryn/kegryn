"""Deepgram Live WebSocket speech recognition adapter."""

from __future__ import annotations

import json
from collections.abc import AsyncIterator

from websockets.asyncio.client import connect
from websockets.exceptions import ConnectionClosed, WebSocketException

from ..common import ProviderDisconnected, ProviderError, stream_websocket_audio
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
                async with stream_websocket_audio(
                    websocket,
                    audio,
                    json.dumps({"type": "CloseStream"}),
                    provider="Deepgram",
                ):
                    async for message in websocket:
                        if not isinstance(message, str):
                            continue
                        payload = json.loads(message)
                        if not isinstance(payload, dict):
                            raise ProviderError("Deepgram returned an invalid event")
                        if payload.get("type") == "Error":
                            raise ProviderError("Deepgram rejected the audio stream")
                        channel = payload.get("channel", {})
                        if not isinstance(channel, dict):
                            continue
                        alternatives = channel.get("alternatives", [])
                        if not alternatives or not isinstance(alternatives, list):
                            continue
                        transcript = alternatives[0].get("transcript", "")
                        endpoint = payload.get("speech_final") is True
                        if not isinstance(transcript, str) or not (transcript or endpoint):
                            continue
                        yield TranscriptEvent(
                            text=transcript,
                            is_final=payload.get("is_final") is True or endpoint,
                            end_of_turn=endpoint,
                        )
        except (ConnectionClosed, OSError) as error:
            raise ProviderDisconnected("transcription stream disconnected") from error
        except (WebSocketException, json.JSONDecodeError) as error:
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
