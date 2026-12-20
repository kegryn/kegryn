"""Cartesia WebSocket streaming text-to-speech adapter."""

from __future__ import annotations

import base64
import json
from collections.abc import AsyncIterator
from urllib.parse import urlencode
from uuid import uuid4

from websockets.asyncio.client import connect
from websockets.exceptions import WebSocketException

from ...frames.audio import AudioFrame
from ..common import ProviderError
from ..events import WordAlignment
from .client import CartesiaConfig


class CartesiaSpeechSynthesizer:
    """Stream raw PCM16 audio from Cartesia Sonic."""

    def __init__(
        self,
        config: CartesiaConfig,
        *,
        voice_id: str,
        sample_rate: int = 24000,
    ) -> None:
        if not voice_id.strip() or sample_rate <= 0:
            raise ValueError("voice_id and sample_rate must be valid")
        self._config = config
        self._voice_id = voice_id
        self._sample_rate = sample_rate

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Yield PCM16 chunks from a Cartesia WebSocket synthesis context."""
        if not text.strip():
            raise ValueError("text must not be empty")
        query = urlencode(
            {
                "api_key": self._config.api_key,
                "cartesia_version": self._config.api_version,
            }
        )
        url = f"{self._config.base_url.rstrip('/')}/tts/websocket?{query}"
        context_id = str(uuid4())
        request = {
            "model_id": self._config.model_id,
            "transcript": text,
            "voice": {"mode": "id", "id": self._voice_id},
            "output_format": {
                "container": "raw",
                "encoding": "pcm_s16le",
                "sample_rate": self._sample_rate,
            },
            "context_id": context_id,
            "add_timestamps": True,
        }
        try:
            async with connect(
                url,
                open_timeout=self._config.timeout,
                close_timeout=5,
                max_size=None,
            ) as websocket:
                await websocket.send(json.dumps(request))
                alignment = WordAlignment(text, self._sample_rate)
                index = 0
                async for message in websocket:
                    if not isinstance(message, str):
                        continue
                    event = json.loads(message)
                    if not isinstance(event, dict):
                        raise ProviderError("Cartesia returned an invalid event")
                    if event.get("error"):
                        raise ProviderError("Cartesia synthesis request failed")
                    timing = event.get("word_timestamps")
                    if isinstance(timing, dict):
                        marks = alignment.update(timing.get("words"), timing.get("end"))
                        if marks:
                            yield AudioFrame(
                                session_id, sequence + index, b"", self._sample_rate, 1, marks
                            )
                            index += 1
                    encoded = event.get("data") or event.get("audio")
                    if isinstance(encoded, str) and encoded:
                        audio = base64.b64decode(encoded, validate=True)
                        if audio:
                            yield AudioFrame(
                                session_id=session_id,
                                sequence=sequence + index,
                                data=audio,
                                sample_rate=self._sample_rate,
                                channels=1,
                            )
                            index += 1
                    if event.get("done"):
                        break
        except (WebSocketException, OSError, ValueError, json.JSONDecodeError) as error:
            raise ProviderError("Cartesia streaming synthesis failed") from error

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        """Collect streamed chunks into the pipeline's audio-frame contract."""
        chunks = [
            frame.data
            async for frame in self.stream_synthesize(
                text,
                session_id=session_id,
                sequence=sequence,
            )
        ]
        if not any(chunks):
            raise ProviderError("Cartesia returned no audio")
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"".join(chunks),
            sample_rate=self._sample_rate,
            channels=1,
        )
