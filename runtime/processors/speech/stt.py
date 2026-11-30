"""Speech-to-text processor for completed user turns."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass, field
from time import monotonic
from typing import cast

from ...frames.audio import AudioFrame
from ...frames.base import Frame
from ...frames.control import ControlFrame
from ...frames.text import TextFrame
from ...pipeline.context import PipelineContext
from ..base import Processor
from ..contracts import AsyncCloseable, SpeechRecognizer


@dataclass(slots=True)
class _Utterance:
    chunks: list[bytes] = field(default_factory=list)
    sample_rate: int | None = None
    channels: int | None = None
    size: int = 0


class STTProcessor(Processor):
    """Buffer normalized audio until a turn ends, then invoke the STT provider."""

    def __init__(
        self,
        recognizer: SpeechRecognizer,
        *,
        max_utterance_bytes: int = 8_000_000,
    ) -> None:
        if max_utterance_bytes <= 0:
            raise ValueError("max_utterance_bytes must be positive")
        self._recognizer = recognizer
        self._max_utterance_bytes = max_utterance_bytes
        self._utterances: dict[str, _Utterance] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, AudioFrame):
            utterance = self._utterances.setdefault(context.session_id, _Utterance())
            if utterance.sample_rate not in (None, frame.sample_rate):
                raise ValueError("sample rate changed during a user utterance")
            if utterance.channels not in (None, frame.channels):
                raise ValueError("channel count changed during a user utterance")
            utterance.sample_rate = frame.sample_rate
            utterance.channels = frame.channels
            utterance.size += len(frame.data)
            if utterance.size > self._max_utterance_bytes:
                self._utterances.pop(context.session_id, None)
                raise ValueError("user utterance exceeds configured size limit")
            utterance.chunks.append(frame.data)
            return (frame,)

        if isinstance(frame, ControlFrame) and frame.action == "user_turn_ended":
            utterance = self._utterances.pop(context.session_id, None)
            if utterance is None or not utterance.chunks:
                return (frame,)
            started_at = monotonic()
            outcome = "success"
            try:
                transcript = await self._recognizer.transcribe(
                    b"".join(utterance.chunks),
                    sample_rate=utterance.sample_rate or 16000,
                    channels=utterance.channels or 1,
                )
            except asyncio.CancelledError:
                outcome = "cancelled"
                raise
            except Exception:
                outcome = "error"
                raise
            finally:
                if context.metrics is not None:
                    labels = {"stage": "stt", "provider": type(self._recognizer).__name__}
                    context.metrics.counter(
                        "runtime_provider_requests_total",
                        {**labels, "outcome": outcome},
                    ).increment()
                    context.metrics.histogram("runtime_provider_request_seconds", labels).observe(
                        monotonic() - started_at
                    )
            if not transcript.strip():
                return (frame,)
            text = TextFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                text=transcript.strip(),
                is_final=True,
                role="user",
            )
            return (text, frame)

        return (frame,)

    async def on_session_end(self, session_id: str) -> None:
        self._utterances.pop(session_id, None)

    async def close(self) -> None:
        """Clear buffered utterances and close an owned provider client."""
        self._utterances.clear()
        if hasattr(self._recognizer, "close"):
            await cast(AsyncCloseable, self._recognizer).close()
