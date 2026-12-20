"""ElevenLabs WebSocket streaming text-to-speech adapter."""

from __future__ import annotations

import base64
import json
from collections.abc import AsyncIterator
from urllib.parse import urlencode

from websockets.exceptions import WebSocketException

from ...frames.audio import AudioFrame
from ..common import ProviderError
from ..common import ProviderSocket as connect
from ..events import WordAlignment
from .client import ElevenLabsConfig


def _word_ends(
    alignment: WordAlignment, timing: object, samples: int
) -> tuple[tuple[int, int], ...]:
    """ElevenLabs character timing is relative to each PCM block."""
    marks = ()
    if isinstance(timing, dict):
        starts = timing.get("charStartTimesMs")
        durations = timing.get("charDurationsMs")
        if (
            isinstance(starts, list)
            and isinstance(durations, list)
            and len(starts) == len(durations)
        ):
            ends = [
                (a + b) / 1000
                for a, b in zip(starts, durations, strict=True)
                if isinstance(a, (int, float))
                and isinstance(b, (int, float))
                and 0 <= a <= 3600000
                and 0 <= b <= 3600000
            ]
            marks = alignment.update(timing.get("chars"), ends, origin=samples)
    return marks


class ElevenLabsSpeechSynthesizer:
    """Stream PCM16 audio from ElevenLabs using its stream-input WebSocket."""

    def __init__(
        self,
        config: ElevenLabsConfig,
        *,
        voice_id: str,
        sample_rate: int = 24000,
        chunk_length_schedule: tuple[int, ...] = (80, 120, 160, 200),
    ) -> None:
        if not voice_id.strip() or sample_rate <= 0:
            raise ValueError("voice_id and sample_rate must be valid")
        if not chunk_length_schedule or any(value <= 0 for value in chunk_length_schedule):
            raise ValueError("chunk length schedule must contain positive values")
        self._config = config
        self._voice_id = voice_id
        self._sample_rate = sample_rate
        self._chunk_schedule = chunk_length_schedule

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        """Yield PCM16 chunks as ElevenLabs synthesizes the supplied text."""
        if not text.strip():
            raise ValueError("text must not be empty")
        query = urlencode(
            {
                "model_id": self._config.model_id,
                "output_format": f"pcm_{self._sample_rate}",
                "sync_alignment": "true",
            }
        )
        url = (
            f"{self._config.base_url.rstrip('/')}/v1/text-to-speech/"
            f"{self._voice_id}/stream-input?{query}"
        )
        try:
            async with connect(
                url,
                additional_headers={"xi-api-key": self._config.api_key},
                open_timeout=self._config.timeout,
                close_timeout=5,
                max_size=1024 * 1024,
            ) as websocket:
                await websocket.send(
                    json.dumps(
                        {
                            "text": " ",
                            "voice_settings": {
                                "stability": 0.5,
                                "similarity_boost": 0.75,
                            },
                            "generation_config": {
                                "chunk_length_schedule": list(self._chunk_schedule)
                            },
                        }
                    )
                )
                await websocket.send(json.dumps({"text": text}))
                await websocket.send(json.dumps({"text": ""}))
                alignment = WordAlignment(text, self._sample_rate)
                samples = 0
                index = 0
                async for message in websocket:
                    if not isinstance(message, str):
                        continue
                    event = json.loads(message)
                    if event.get("error"):
                        raise ProviderError("ElevenLabs synthesis request failed")
                    encoded = event.get("audio")
                    if isinstance(encoded, str) and encoded:
                        audio = base64.b64decode(encoded, validate=True)
                        if audio:
                            marks = _word_ends(alignment, event.get("alignment"), samples)
                            yield AudioFrame(
                                session_id=session_id,
                                sequence=sequence + index,
                                data=audio,
                                sample_rate=self._sample_rate,
                                channels=1,
                                word_ends=marks,
                            )
                            index += 1
                            samples += len(audio) // 2
                    if event.get("isFinal") or event.get("is_final"):
                        break
        except (WebSocketException, OSError, ValueError, json.JSONDecodeError) as error:
            raise ProviderError("ElevenLabs streaming synthesis failed") from error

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
        if not chunks:
            raise ProviderError("ElevenLabs returned no audio")
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"".join(chunks),
            sample_rate=self._sample_rate,
            channels=1,
        )
