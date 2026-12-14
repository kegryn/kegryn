"""Live streaming speech-to-text processor for user turns."""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator
from contextlib import aclosing
from dataclasses import dataclass, field
from time import monotonic
from typing import cast

from .contracts import (
    AsyncCloseable,
    AudioFrame,
    ControlFrame,
    Frame,
    PipelineContext,
    Processor,
    SessionCloseable,
    StreamingSpeechRecognizer,
    TextFrame,
    TranscriptEvent,
)


@dataclass(slots=True)
class _Utterance:
    audio: asyncio.Queue[bytes | None]
    events: list[TranscriptEvent] = field(default_factory=list)
    task: asyncio.Task[None] | None = None
    sample_rate: int | None = None
    channels: int | None = None
    size: int = 0


class STTProcessor(Processor):
    """Forward audio chunks to a live STT stream while the user is speaking.

    The provider stream runs concurrently with audio ingress. Transcript events
    are collected until the ordered user-turn-end control arrives; only then is
    the finalized transcript passed downstream to privacy and LLM stages.
    """

    def __init__(
        self,
        recognizer: StreamingSpeechRecognizer,
        *,
        max_utterance_bytes: int = 8_000_000,
        max_pending_chunks: int = 64,
    ) -> None:
        if max_utterance_bytes <= 0:
            raise ValueError("max_utterance_bytes must be positive")
        if max_pending_chunks <= 0:
            raise ValueError("max_pending_chunks must be positive")
        self._recognizer = recognizer
        self._max_utterance_bytes = max_utterance_bytes
        self._max_pending_chunks = max_pending_chunks
        self._utterances: dict[str, _Utterance] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        session_id = context.session_id
        if isinstance(frame, AudioFrame):
            utterance = self._utterances.get(session_id)
            if utterance is None:
                utterance = _Utterance(
                    audio=asyncio.Queue(maxsize=self._max_pending_chunks),
                    sample_rate=frame.sample_rate,
                    channels=frame.channels,
                )
                utterance.task = asyncio.create_task(
                    self._consume_stream(utterance),
                    name=f"stt-stream:{session_id}",
                )
                self._utterances[session_id] = utterance

            if utterance.sample_rate != frame.sample_rate:
                await self._discard_utterance(session_id)
                raise ValueError("sample rate changed during a user utterance")
            if utterance.channels != frame.channels:
                await self._discard_utterance(session_id)
                raise ValueError("channel count changed during a user utterance")
            if utterance.task is not None and utterance.task.done():
                await utterance.task
                raise RuntimeError("STT provider stream ended before the user turn ended")
            utterance.size += len(frame.data)
            if utterance.size > self._max_utterance_bytes:
                await self._discard_utterance(session_id)
                raise ValueError("user utterance exceeds configured size limit")
            if frame.data:
                try:
                    async with asyncio.timeout(5):
                        await utterance.audio.put(frame.data)
                except TimeoutError:
                    await self._discard_utterance(session_id)
                    raise
            return ()

        if isinstance(frame, ControlFrame) and frame.action == "user_turn_ended":
            utterance = self._utterances.pop(session_id, None)
            if utterance is None:
                return (frame,)

            started_at = monotonic()
            outcome = "success"
            try:
                async with asyncio.timeout(10):
                    await utterance.audio.put(None)
                    if utterance.task is not None:
                        await utterance.task
                transcript = self._final_transcript(utterance.events)
            except asyncio.CancelledError:
                outcome = "cancelled"
                if utterance.task is not None and not utterance.task.done():
                    utterance.task.cancel()
                    await asyncio.gather(utterance.task, return_exceptions=True)
                raise
            except Exception:
                if utterance.task is not None and not utterance.task.done():
                    utterance.task.cancel()
                    await asyncio.gather(utterance.task, return_exceptions=True)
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

            if not transcript:
                return (frame,)
            text = TextFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                text=transcript,
                is_final=True,
                role="user",
            )
            return (text, frame)

        return (frame,)

    async def _consume_stream(self, utterance: _Utterance) -> None:
        async def audio_chunks() -> AsyncIterator[bytes]:
            while True:
                chunk = await utterance.audio.get()
                if chunk is None:
                    return
                yield chunk

        stream = self._recognizer.stream_transcribe(
            audio_chunks(),
            sample_rate=utterance.sample_rate or 16000,
            channels=utterance.channels or 1,
        )
        async with aclosing(stream):
            async for event in stream:
                utterance.events.append(event)

    @staticmethod
    def _final_transcript(events: list[TranscriptEvent]) -> str:
        """Normalize provider segment events into one final user transcript."""
        finalized = [
            event.text.strip() for event in events if event.is_final and event.text.strip()
        ]
        if finalized:
            # Some providers return a cumulative final turn; others return
            # successive finalized segments. Avoid duplicating cumulative text.
            transcript = finalized[0]
            for segment in finalized[1:]:
                if segment == transcript or transcript.endswith(segment):
                    continue
                if segment.startswith(transcript):
                    transcript = segment
                else:
                    transcript = f"{transcript} {segment}"
            return transcript.strip()
        return ""

    async def _discard_utterance(self, session_id: str) -> None:
        utterance = self._utterances.pop(session_id, None)
        if utterance is None or utterance.task is None:
            return
        if not utterance.task.done():
            utterance.task.cancel()
        await asyncio.gather(utterance.task, return_exceptions=True)

    async def on_session_end(self, session_id: str) -> None:
        await self._discard_utterance(session_id)
        if hasattr(self._recognizer, "close_session"):
            await cast(SessionCloseable, self._recognizer).close_session(session_id)

    async def close(self) -> None:
        sessions = tuple(self._utterances)
        await asyncio.gather(
            *(self._discard_utterance(session_id) for session_id in sessions),
            return_exceptions=True,
        )
        if hasattr(self._recognizer, "close"):
            await cast(AsyncCloseable, self._recognizer).close()
