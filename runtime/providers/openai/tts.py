"""OpenAI streaming text-to-speech adapter."""

from __future__ import annotations

from collections.abc import AsyncIterator

import httpx

from ...frames.audio import AudioFrame
from ..common import ProviderDisconnected, ProviderError, raise_for_provider_error
from .client import create_client


class OpenAISpeechSynthesizer:
    """Stream 24 kHz mono PCM16 audio using an explicitly selected model.

    The model is required because the Speech API model catalog has a published
    deprecation schedule; callers must choose a currently supported model.
    """

    def __init__(
        self,
        api_key: str,
        *,
        model: str,
        voice: str = "alloy",
        chunk_bytes: int = 4096,
        timeout: float = 60.0,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        if not model.strip() or not voice.strip():
            raise ValueError("OpenAI model and voice must not be empty")
        if chunk_bytes < 2:
            raise ValueError("chunk_bytes must be at least two")
        self._model = model
        self._voice = voice
        self._chunk_bytes = chunk_bytes + (chunk_bytes % 2)
        self._client = client or create_client(api_key, timeout=timeout)
        self._owns_client = client is None

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Yield aligned PCM16 chunks as the speech response arrives."""
        if not text.strip():
            raise ValueError("text must not be empty")
        payload = {
            "model": self._model,
            "voice": self._voice,
            "input": text,
            "response_format": "pcm",
            "stream_format": "audio",
        }
        try:
            async with self._client.stream("POST", "/audio/speech", json=payload) as response:
                raise_for_provider_error(response)
                pending = b""
                chunk_index = 0
                async for chunk in response.aiter_bytes(self._chunk_bytes):
                    pending += chunk
                    aligned_size = len(pending) - (len(pending) % 2)
                    if aligned_size:
                        data, pending = pending[:aligned_size], pending[aligned_size:]
                        yield AudioFrame(
                            session_id=session_id,
                            sequence=sequence + chunk_index,
                            data=data,
                            sample_rate=24000,
                            channels=1,
                        )
                        chunk_index += 1
                if not chunk_index and not pending:
                    raise ProviderDisconnected("OpenAI speech stream ended before audio")
                if pending:
                    raise ProviderError("OpenAI returned an incomplete PCM16 sample")
        except httpx.TransportError:
            raise ProviderDisconnected("provider transport unavailable") from None
        except httpx.HTTPError as error:
            raise ProviderError("OpenAI speech streaming request failed") from error

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        """Collect streamed PCM chunks for the pipeline's frame contract."""
        chunks = [
            frame.data
            async for frame in self.stream_synthesize(
                text,
                session_id=session_id,
                sequence=sequence,
            )
        ]
        if not chunks:
            raise ProviderError("OpenAI speech API returned no audio")
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"".join(chunks),
            sample_rate=24000,
            channels=1,
        )

    async def prewarm(self) -> None:
        await self._client.head("/models")

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
