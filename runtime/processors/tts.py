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
from .tts_chunking import extract_text_chunks
from .tts_session import TTSSessionState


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
        self._session_state = TTSSessionState()

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        session_id = context.session_id
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            self._session_state.clear_turn(session_id)
            active = self._session_state.active_task(session_id)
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

        buffered = self._session_state.text_buffer(session_id) + frame.text
        chunks, remainder = extract_text_chunks(
            buffered,
            final=frame.is_final,
            max_chunk_chars=self._max_chunk_chars,
        )
        self._session_state.set_text_buffer(session_id, remainder)

        if not chunks:
            return ()

        emitter = context.emit_from
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")
        next_stage = context.processor_index + 1
        next_sequence = self._session_state.audio_sequence(session_id, frame.sequence)

        task = asyncio.current_task()
        if task is None:
            raise RuntimeError("TTS processing requires an asyncio task")
        self._session_state.set_active_task(session_id, task)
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
                context.metrics.histogram("runtime_provider_request_seconds", labels).observe(
                    monotonic() - synthesis_started
                )
                if first_audio_at is not None:
                    context.metrics.histogram(
                        "runtime_provider_time_to_first_audio_seconds", labels
                    ).observe(first_audio_at - synthesis_started)
            self._session_state.clear_active_task(session_id, task)

        self._session_state.set_audio_sequence(session_id, next_sequence)
        return ()

    async def on_session_end(self, session_id: str) -> None:
        self._session_state.clear_session(session_id)
        await self._cancel_active(session_id)
        if hasattr(self._synthesizer, "close_session"):
            await cast(SessionCloseable, self._synthesizer).close_session(session_id)

    async def close(self) -> None:
        sessions = self._session_state.active_session_ids()
        results = await asyncio.gather(
            *(self._cancel_active(session_id) for session_id in sessions),
            return_exceptions=True,
        )
        self._session_state.clear_all()
        failures = [item for item in results if isinstance(item, BaseException)]
        if hasattr(self._synthesizer, "close"):
            try:
                await cast(AsyncCloseable, self._synthesizer).close()
            except BaseException as error:
                failures.append(error)
        if failures:
            raise BaseExceptionGroup("TTS cleanup failed", failures)

    async def _cancel_active(self, session_id: str) -> None:
        task = self._session_state.active_task(session_id)
        if task is None or task is asyncio.current_task() or task.done():
            if task is not None:
                self._session_state.clear_active_task(session_id, task)
            return
        task.cancel()
        try:
            await task
        except asyncio.CancelledError:
            pass
        finally:
            self._session_state.clear_active_task(session_id, task)
