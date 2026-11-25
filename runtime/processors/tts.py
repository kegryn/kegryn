"""Incremental text-to-speech with session-scoped barge-in cleanup."""

from __future__ import annotations

import asyncio
from contextlib import aclosing
from time import monotonic
from typing import cast

from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import (
    AsyncCloseable,
    SessionCloseable,
    SpeechSynthesizer,
    StreamingSpeechSynthesizer,
)


class TTSProcessor(Processor):
    """Synthesize sentence-sized text chunks as the model streams."""

    def __init__(
        self,
        synthesizer: SpeechSynthesizer,
        *,
        max_chunk_chars: int = 180,
    ) -> None:
        if max_chunk_chars < 32:
            raise ValueError("max_chunk_chars must be at least 32")
        self._synthesizer = synthesizer
        self._max_chunk_chars = max_chunk_chars
        self._text_buffers: dict[str, str] = {}
        self._audio_sequences: dict[str, int] = {}
        self._active_tasks: dict[str, asyncio.Task[object]] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        session_id = context.session_id
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            self._text_buffers.pop(session_id, None)
            self._audio_sequences.pop(session_id, None)
            active = self._active_tasks.get(session_id)
            current = asyncio.current_task()
            if active is not None and active is not current and not active.done():
                active.cancel()
                try:
                    await active
                except asyncio.CancelledError:
                    pass
                except Exception:
                    pass
            return (frame,)
        if not isinstance(frame, TextFrame) or frame.role != "assistant":
            return (frame,)

        buffered = self._text_buffers.get(session_id, "") + frame.text
        chunks, remainder = self._extract_chunks(
            buffered,
            final=frame.is_final,
            max_chunk_chars=self._max_chunk_chars,
        )
        if remainder:
            self._text_buffers[session_id] = remainder
        else:
            self._text_buffers.pop(session_id, None)

        if not chunks:
            return ()

        emitter = context.emit_from
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")
        next_stage = context.processor_index + 1
        next_sequence = self._audio_sequences.setdefault(session_id, frame.sequence)

        task = asyncio.current_task()
        if task is None:
            raise RuntimeError("TTS processing requires an asyncio task")
        self._active_tasks[session_id] = task
        synthesis_started = monotonic()
        first_audio_at: float | None = None
        outcome = "success"
        try:
            for text in chunks:
                if hasattr(self._synthesizer, "stream_synthesize"):
                    synthesizer = cast(StreamingSpeechSynthesizer, self._synthesizer)
                    stream = synthesizer.stream_synthesize(
                        text,
                        session_id=frame.session_id,
                        sequence=next_sequence,
                    )
                    async with aclosing(stream) as audio_stream:
                        async for audio in audio_stream:
                            emitted = AudioFrame(
                                session_id=audio.session_id,
                                sequence=next_sequence,
                                data=audio.data,
                                sample_rate=audio.sample_rate,
                                channels=audio.channels,
                            )
                            if first_audio_at is None:
                                first_audio_at = monotonic()
                            await emitter(emitted, next_stage)
                            next_sequence += 1
                else:
                    audio = await self._synthesizer.synthesize(
                        text,
                        session_id=frame.session_id,
                        sequence=next_sequence,
                    )
                    emitted = AudioFrame(
                        session_id=audio.session_id,
                        sequence=next_sequence,
                        data=audio.data,
                        sample_rate=audio.sample_rate,
                        channels=audio.channels,
                    )
                    if first_audio_at is None:
                        first_audio_at = monotonic()
                    await emitter(emitted, next_stage)
                    next_sequence += 1
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            if context.metrics is not None:
                labels = {"stage": "tts", "provider": type(self._synthesizer).__name__}
                context.metrics.counter(
                    "runtime_provider_requests_total", {**labels, "outcome": outcome}
                ).increment()
                context.metrics.histogram(
                    "runtime_provider_request_seconds", labels
                ).observe(monotonic() - synthesis_started)
                if first_audio_at is not None:
                    context.metrics.histogram(
                        "runtime_provider_time_to_first_audio_seconds", labels
                    ).observe(first_audio_at - synthesis_started)
            if self._active_tasks.get(session_id) is task:
                self._active_tasks.pop(session_id, None)

        self._audio_sequences[session_id] = next_sequence
        return ()

    @staticmethod
    def _extract_chunks(
        text: str,
        *,
        final: bool,
        max_chunk_chars: int,
    ) -> tuple[tuple[str, ...], str]:
        """Split on sentence boundaries, with a bounded fallback for long text."""
        chunks: list[str] = []
        remaining = text

        while remaining:
            boundary = next(
                (
                    index + 1
                    for index, character in enumerate(remaining)
                    if character in ".!?;:" and (
                        index + 1 == len(remaining)
                        or remaining[index + 1].isspace()
                    )
                ),
                None,
            )
            if boundary is not None:
                chunk = remaining[:boundary].strip()
                remaining = remaining[boundary:].lstrip()
                if chunk:
                    chunks.append(chunk)
                continue

            if len(remaining) > max_chunk_chars:
                split_at = remaining.rfind(" ", 0, max_chunk_chars + 1)
                if split_at <= 0:
                    split_at = max_chunk_chars
                chunk = remaining[:split_at].strip()
                remaining = remaining[split_at:].lstrip()
                if chunk:
                    chunks.append(chunk)
                continue

            break

        if final and remaining.strip():
            chunks.append(remaining.strip())
            remaining = ""

        return tuple(chunks), remaining

    async def on_session_end(self, session_id: str) -> None:
        self._text_buffers.pop(session_id, None)
        self._audio_sequences.pop(session_id, None)
        await self._cancel_active(session_id)
        if hasattr(self._synthesizer, "close_session"):
            await cast(SessionCloseable, self._synthesizer).close_session(session_id)

    async def close(self) -> None:
        sessions = tuple(self._active_tasks)
        results = await asyncio.gather(
            *(self._cancel_active(session_id) for session_id in sessions),
            return_exceptions=True,
        )
        self._text_buffers.clear()
        self._audio_sequences.clear()
        self._active_tasks.clear()
        failures = [item for item in results if isinstance(item, BaseException)]
        if hasattr(self._synthesizer, "close"):
            try:
                await cast(AsyncCloseable, self._synthesizer).close()
            except BaseException as error:
                failures.append(error)
        if failures:
            raise BaseExceptionGroup("TTS cleanup failed", failures)

    async def _cancel_active(self, session_id: str) -> None:
        task = self._active_tasks.get(session_id)
        if task is None or task is asyncio.current_task() or task.done():
            self._active_tasks.pop(session_id, None)
            return
        task.cancel()
        try:
            await task
        except asyncio.CancelledError:
            pass
        finally:
            if self._active_tasks.get(session_id) is task:
                self._active_tasks.pop(session_id, None)
