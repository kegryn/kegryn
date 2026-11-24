"""AssemblyAI persistent WebSocket streaming text-to-speech adapter."""

from __future__ import annotations

import asyncio
import base64
import json
from collections.abc import AsyncIterator
from urllib.parse import urlencode

from websockets.asyncio.client import ClientConnection, connect
from websockets.exceptions import WebSocketException

from ...frames.audio import AudioFrame
from ..common import ProviderError


class AssemblyAISpeechSynthesizer:
    """Keep one TTS WebSocket per call and stream each flushed response."""

    def __init__(
        self,
        api_key: str,
        *,
        voice_id: str = "aai-kyla",
        language: str = "english",
        sample_rate: int = 24000,
        base_url: str = "wss://tts.us.assemblyai.com",
        timeout: float = 30.0,
    ) -> None:
        if not api_key.strip() or not voice_id.strip() or not language.strip():
            raise ValueError("AssemblyAI API key, voice ID, and language are required")
        if not base_url.startswith("wss://") or sample_rate <= 0 or timeout <= 0:
            raise ValueError("invalid AssemblyAI TTS connection settings")
        self._api_key = api_key
        self._voice_id = voice_id
        self._language = language
        self._sample_rate = sample_rate
        self._base_url = base_url.rstrip("/")
        self._timeout = timeout
        self._connections: dict[str, ClientConnection] = {}
        self._locks: dict[str, asyncio.Lock] = {}

    def _url(self) -> str:
        query = urlencode(
            {
                "voice_id": self._voice_id,
                "language": self._language,
                "sample_rate": self._sample_rate,
                "encoding": "pcm_s16le",
            }
        )
        return f"{self._base_url}/v1/ws?{query}"

    async def _connection(self, session_id: str) -> ClientConnection:
        connection = self._connections.get(session_id)
        if connection is not None and not connection.close_code:
            return connection

        connection = await connect(
            self._url(),
            additional_headers={"Authorization": self._api_key},
            open_timeout=self._timeout,
            close_timeout=5,
            max_size=None,
        )
        try:
            first = await asyncio.wait_for(
                connection.recv(),
                timeout=self._timeout,
            )
        except TimeoutError as error:
            await connection.close()
            raise ProviderError("AssemblyAI TTS session greeting timed out") from error
        if not isinstance(first, str):
            await connection.close()
            raise ProviderError("AssemblyAI TTS returned an invalid session greeting")
        greeting = json.loads(first)
        if not isinstance(greeting, dict):
            await connection.close()
            raise ProviderError("AssemblyAI TTS returned an invalid session greeting")
        if greeting.get("type") == "Error":
            await connection.close()
            raise ProviderError("AssemblyAI TTS rejected the session")
        if greeting.get("type") != "Begin":
            await connection.close()
            raise ProviderError("AssemblyAI TTS did not begin the session")
        self._connections[session_id] = connection
        return connection

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Send text and flush it, yielding base64-decoded PCM16 audio chunks."""
        if not text.strip():
            raise ValueError("text must not be empty")
        lock = self._locks.setdefault(session_id, asyncio.Lock())
        async with lock:
            connection = await self._connection(session_id)
            try:
                for offset in range(0, len(text), 2000):
                    await connection.send(
                        json.dumps({"type": "Generate", "text": text[offset : offset + 2000]})
                    )
                await connection.send(json.dumps({"type": "Flush"}))
                index = 0
                async for message in connection:
                    if not isinstance(message, str):
                        continue
                    event = json.loads(message)
                    if not isinstance(event, dict):
                        raise ProviderError("AssemblyAI TTS returned an invalid event")
                    event_type = event.get("type")
                    if event_type == "Error":
                        await self.close_session(session_id)
                        raise ProviderError("AssemblyAI TTS synthesis failed")
                    if event_type == "Audio":
                        encoded = event.get("audio")
                        if not isinstance(encoded, str):
                            continue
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
                    elif event_type == "FlushDone":
                        break
                    elif event_type == "Termination":
                        self._connections.pop(session_id, None)
                        break
            except asyncio.CancelledError:
                await asyncio.shield(
                    self._cancel_and_drain(session_id, connection)
                )
                raise
            except (WebSocketException, OSError, ValueError, json.JSONDecodeError) as error:
                await self.close_session(session_id)
                raise ProviderError("AssemblyAI TTS streaming failed") from error

    async def _cancel_and_drain(
        self,
        session_id: str,
        connection: ClientConnection,
    ) -> None:
        """Cancel the active synthesis and drain its tail before reusing the socket."""
        try:
            await connection.send(json.dumps({"type": "Cancel"}))
            async with asyncio.timeout(self._timeout):
                async for message in connection:
                    if not isinstance(message, str):
                        continue
                    event = json.loads(message)
                    if not isinstance(event, dict):
                        continue
                    if event.get("type") == "Cancelled":
                        return
                    if event.get("type") == "Termination":
                        self._connections.pop(session_id, None)
                        return
        except (
            WebSocketException,
            OSError,
            TimeoutError,
            ValueError,
            json.JSONDecodeError,
        ):
            await self.close_session(session_id)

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
            raise ProviderError("AssemblyAI TTS returned no audio")
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"".join(chunks),
            sample_rate=self._sample_rate,
            channels=1,
        )

    async def close_session(self, session_id: str) -> None:
        """Terminate and remove one call's persistent TTS connection."""
        connection = self._connections.pop(session_id, None)
        self._locks.pop(session_id, None)
        if connection is not None:
            try:
                await connection.send(json.dumps({"type": "Terminate"}))
                await connection.close()
            except WebSocketException:
                await connection.close()

    async def close(self) -> None:
        """Terminate all provider sessions owned by this adapter."""
        session_ids = tuple(self._connections)
        await asyncio.gather(
            *(self.close_session(session_id) for session_id in session_ids)
        )
