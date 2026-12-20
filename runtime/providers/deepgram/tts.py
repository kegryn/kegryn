"""Deepgram Speak WebSocket streaming text-to-speech adapter."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator
from urllib.parse import urlencode

from websockets.asyncio.client import ClientConnection
from websockets.exceptions import WebSocketException

from ...frames.audio import AudioFrame
from ..common import ProviderDisconnected, ProviderError, websocket_error
from ..common import ProviderSocket as connect
from .client import DeepgramConfig


class DeepgramSpeechSynthesizer:
    """Stream raw PCM16 audio from Deepgram Aura."""

    def __init__(
        self,
        config: DeepgramConfig,
        *,
        voice: str = "aura-2-thalia-en",
        sample_rate: int = 24000,
    ) -> None:
        if not voice.strip() or sample_rate <= 0:
            raise ValueError("voice and sample_rate must be valid")
        self._config = config
        self._voice = voice
        self._sample_rate = sample_rate

        self._lock = asyncio.Lock()
        self._socket: ClientConnection | None = None
        self._session: str | None = None

    async def _connect(self) -> ClientConnection:
        if self._socket is not None and self._socket.close_code is None:
            return self._socket
        query = urlencode(
            {
                "model": self._voice,
                "encoding": "linear16",
                "sample_rate": self._sample_rate,
            }
        )
        url = f"{self._config.base_url.rstrip('/')}/v1/speak?{query}"
        self._socket = await connect(
            url,
            additional_headers={"Authorization": f"Token {self._config.api_key}"},
            open_timeout=min(self._config.timeout, 3),
            close_timeout=1,
            max_size=4 * 1024 * 1024,
        )
        return self._socket

    async def prewarm(self) -> None:
        async with self._lock:
            await self._connect()

    async def close(self) -> None:
        socket, self._socket = self._socket, None
        self._session = None
        if socket:
            await socket.close()

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Yield audio frames until Deepgram confirms the flush."""
        if not text.strip():
            raise ValueError("text must not be empty")
        async with self._lock:
            if self._session is not None and self._session != session_id:
                await self.close()
            flushed = False
            try:
                websocket = await self._connect()
                self._session = session_id
                await websocket.send(json.dumps({"type": "Speak", "text": text}))
                await websocket.send(json.dumps({"type": "Flush"}))
                index = 0
                async for message in websocket:
                    if isinstance(message, bytes):
                        if message:
                            yield AudioFrame(
                                session_id=session_id,
                                sequence=sequence + index,
                                data=message,
                                sample_rate=self._sample_rate,
                                channels=1,
                            )
                            index += 1
                        continue
                    event = json.loads(message)
                    if not isinstance(event, dict):
                        raise ProviderError("Deepgram returned an invalid event")
                    if event.get("type") == "Error":
                        raise ProviderError("Deepgram rejected the speech request")
                    if event.get("type") == "Flushed":
                        if not index:
                            raise ProviderError("Deepgram returned no audio")
                        flushed = True
                        return
                raise ProviderDisconnected("Deepgram disconnected before flush")
            except (WebSocketException, OSError, json.JSONDecodeError) as error:
                raise websocket_error(error) from None
            finally:
                # Only a confirmed flush bounds the audio belonging to this request.
                if not flushed:
                    await self.close()

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        """Collect streamed audio for the pipeline's single-frame contract."""
        chunks = [
            frame.data
            async for frame in self.stream_synthesize(
                text,
                session_id=session_id,
                sequence=sequence,
            )
        ]
        if not chunks:
            raise ProviderError("Deepgram returned no audio")
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"".join(chunks),
            sample_rate=self._sample_rate,
            channels=1,
        )
