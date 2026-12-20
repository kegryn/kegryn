"""Live streaming speech-to-text processor for user turns."""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator
from contextlib import aclosing
from dataclasses import dataclass, field
from time import monotonic
from typing import cast

from ..context.aggregation import Transcript
from ..execution.deadlines import Circuit
from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from ..pipeline.processor import Processor
from ..providers.common import ProviderDisconnected, RateLimited
from ..providers.contracts import AsyncCloseable, SessionCloseable, StreamingSpeechRecognizer
from ..turns.detection import EndpointSignal


@dataclass(slots=True)
class _Utterance:
    audio: asyncio.Queue[bytes | None]
    endpoint: EndpointSignal | None = None
    transcript: Transcript = field(default_factory=Transcript)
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
        circuit: Circuit | None = None,
        max_utterance_bytes: int = 8_000_000,
        max_pending_chunks: int = 64,
    ) -> None:
        if max_utterance_bytes <= 0:
            raise ValueError("max_utterance_bytes must be positive")
        if max_pending_chunks <= 0:
            raise ValueError("max_pending_chunks must be positive")
        self._circuit = circuit or Circuit()
        self._recognizer = recognizer
        self._max_utterance_bytes = max_utterance_bytes
        self._max_pending_chunks = max_pending_chunks
        self._utterances: dict[str, _Utterance] = {}
        self._failed_turns: set[str] = set()

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        session_id = context.session_id
        if isinstance(frame, AudioFrame):
            if session_id in self._failed_turns:
                return ()
            utterance = self._utterances.get(session_id)
            if utterance is None:
                utterance = _Utterance(
                    # Reserve a slot for the end marker even under backpressure.
                    audio=asyncio.Queue(maxsize=self._max_pending_chunks + 1),
                    endpoint=context.turns.endpoint if context.turns else None,
                    sample_rate=frame.sample_rate,
                    channels=frame.channels,
                )
                utterance.task = asyncio.create_task(
                    self._consume_stream(utterance, context),
                    name=f"stt-stream:{session_id}",
                )
                self._utterances[session_id] = utterance

            if utterance.sample_rate != frame.sample_rate:
                await self._discard_utterance(session_id)
                raise ValueError("sample rate changed during a user utterance")
            if utterance.channels != frame.channels:
                await self._discard_utterance(session_id)
                raise ValueError("channel count changed during a user utterance")
            try:
                if utterance.task is not None and utterance.task.done():
                    await utterance.task
                    raise RuntimeError("STT provider ended before turn completion")
                utterance.size += len(frame.data)
                if utterance.size > self._max_utterance_bytes:
                    raise ValueError("user utterance exceeds configured size limit")
                if frame.data:
                    if utterance.audio.qsize() >= self._max_pending_chunks:
                        raise BufferError("STT provider fell behind live audio")
                    utterance.audio.put_nowait(frame.data)
            except Exception:
                # Do not interpret the tail of a broken command as a new command.
                self._failed_turns.add(session_id)
                await self._discard_utterance(session_id)
                raise
            return ()

        if isinstance(frame, ControlFrame) and frame.action == "user_turn_ended":
            self._failed_turns.discard(session_id)
            utterance = self._utterances.pop(session_id, None)
            if utterance is None:
                return (frame,)

            started_at = monotonic()
            outcome = "success"
            try:
                async with asyncio.timeout(10) as deadline:
                    utterance.audio.put_nowait(None)
                    if utterance.task is not None:
                        await utterance.task
                transcript = utterance.transcript.text
            except (asyncio.CancelledError, Exception) as error:
                if isinstance(error, TimeoutError) and deadline.expired():
                    self._circuit.failed(error)
                outcome = "cancelled" if isinstance(error, asyncio.CancelledError) else "error"
                await self._stop_stream(utterance)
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

    async def _consume_stream(self, utterance: _Utterance, context: PipelineContext) -> None:
        # One reconnect is safe only while we can reproduce the entire prefix.
        # Never replay a finished turn, provider results, or arbitrarily old audio.
        rate = utterance.sample_rate or 16000
        channels = utterance.channels or 1
        retry_window = 0.32
        limit = int(rate * channels * 2 * retry_window)
        prefix = bytearray()
        started = monotonic()
        ended = False
        consumed = 0
        first = True

        async def audio_chunks(replay: bool) -> AsyncIterator[bytes]:
            nonlocal ended, consumed
            if replay and prefix:
                consumed += len(prefix)
                yield bytes(prefix)
            while True:
                chunk = await utterance.audio.get()
                if chunk is None:
                    ended = True
                    return
                if not replay and utterance.size <= limit and not utterance.transcript.observed:
                    prefix.extend(chunk)
                elif prefix:
                    prefix.clear()
                consumed += len(chunk)
                yield chunk

        for attempt in range(2):
            consumed = 0
            try:
                with self._circuit.attempt():
                    stream = self._recognizer.stream_transcribe(
                        audio_chunks(bool(attempt)), sample_rate=rate, channels=channels
                    )
                    async with aclosing(stream):
                        async for event in stream:
                            if first and event.text.strip() and context.metrics:
                                first = False
                                context.metrics.histogram(
                                    "runtime_provider_time_to_first_transcript_seconds",
                                    {"provider": type(self._recognizer).__name__},
                                ).observe(monotonic() - started)
                            if (
                                event.end_of_turn
                                and event.is_final
                                and not ended
                                and utterance.endpoint
                            ):
                                utterance.endpoint.confirmed = True
                            utterance.transcript.update(event.text, final=event.is_final)
                    if not ended:
                        raise ConnectionError("STT provider closed before end of audio")
                    return
            except RateLimited:
                raise
            except (OSError, ProviderDisconnected):
                if (
                    attempt
                    or ended
                    or utterance.transcript.observed
                    or utterance.size > limit
                    or monotonic() - started >= retry_window
                ):
                    raise
                await asyncio.sleep(0.05)
                if monotonic() - started >= retry_window:
                    raise
            finally:
                if meter := context.usage.get("stt"):
                    meter.record(
                        context.metrics, "stt", "audio_seconds", consumed / (rate * channels * 2)
                    )

    async def _discard_utterance(self, session_id: str) -> None:
        utterance = self._utterances.pop(session_id, None)
        if utterance is not None:
            await self._stop_stream(utterance)

    @staticmethod
    async def _stop_stream(utterance: _Utterance) -> None:
        if utterance.task is None:
            return
        if not utterance.task.done():
            utterance.task.cancel()
        await asyncio.gather(utterance.task, return_exceptions=True)

    async def on_session_end(self, session_id: str) -> None:
        self._failed_turns.discard(session_id)
        await self._discard_utterance(session_id)
        if hasattr(self._recognizer, "close_session"):
            await cast(SessionCloseable, self._recognizer).close_session(session_id)

    async def close(self) -> None:
        self._failed_turns.clear()
        sessions = tuple(self._utterances)
        await asyncio.gather(
            *(self._discard_utterance(session_id) for session_id in sessions),
            return_exceptions=True,
        )
        if hasattr(self._recognizer, "close"):
            await cast(AsyncCloseable, self._recognizer).close()
