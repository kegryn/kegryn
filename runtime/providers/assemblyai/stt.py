"""AssemblyAI real-time streaming speech recognition adapter."""

from __future__ import annotations

import json
from collections.abc import AsyncIterator

from websockets.asyncio.client import connect
from websockets.exceptions import ConnectionClosed, WebSocketException

from ..common import ProviderDisconnected, ProviderError, stream_websocket_audio
from ..events import TranscriptEvent
from .client import AssemblyAIConfig


class AssemblyAISpeechRecognizer:
    """Stream PCM audio to AssemblyAI and emit partial/final transcript turns."""

    def __init__(self, config: AssemblyAIConfig) -> None:
        self._config = config

    async def stream_transcribe(
        self,
        audio: AsyncIterator[bytes],
        *,
        sample_rate: int,
        channels: int = 1,
    ) -> AsyncIterator[TranscriptEvent]:
        """Yield transcript events while consuming a live audio stream."""
        if channels != 1:
            raise ValueError("AssemblyAI streaming transcription requires mono audio")
        try:
            async with connect(
                self._config.transcription_url(sample_rate),
                additional_headers={"Authorization": self._config.api_key},
                open_timeout=self._config.timeout,
                close_timeout=5,
                max_size=None,
            ) as websocket:
                async with stream_websocket_audio(
                    websocket,
                    audio,
                    json.dumps({"type": "Terminate"}),
                    provider="AssemblyAI",
                ):
                    async for message in websocket:
                        if not isinstance(message, str):
                            continue
                        event = json.loads(message)
                        if not isinstance(event, dict):
                            raise ProviderError("AssemblyAI returned an invalid event")
                        if event.get("type") == "Turn":
                            transcript = event.get("transcript", "")
                            endpoint = event.get("end_of_turn") is True
                            if isinstance(transcript, str) and (transcript or endpoint):
                                yield TranscriptEvent(
                                    text=transcript,
                                    is_final=endpoint,
                                    end_of_turn=endpoint,
                                )
                        elif event.get("type") == "Termination":
                            break
                        elif event.get("error"):
                            raise ProviderError("AssemblyAI rejected the audio stream")
        except (ConnectionClosed, OSError) as error:
            raise ProviderDisconnected("transcription stream disconnected") from error
        except (WebSocketException, json.JSONDecodeError) as error:
            raise ProviderError("AssemblyAI streaming transcription failed") from error

    async def transcribe(
        self,
        audio: bytes,
        *,
        sample_rate: int,
        channels: int,
    ) -> str:
        """Transcribe a complete PCM audio buffer."""
        if channels != 1:
            raise ValueError("AssemblyAI adapter currently requires mono audio")

        async def audio_chunks() -> AsyncIterator[bytes]:
            yield audio

        transcript = ""
        async for event in self.stream_transcribe(
            audio_chunks(),
            sample_rate=sample_rate,
        ):
            if event.is_final:
                transcript = event.text
        return transcript
