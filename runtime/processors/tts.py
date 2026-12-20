from __future__ import annotations

import asyncio
from contextlib import aclosing
from time import monotonic
from typing import cast

from ..context.aggregation import extract_text_chunks
from ..execution.deadlines import Circuit, bounded_stream
from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from ..pipeline.processor import Processor
from ..providers.contracts import (
    AsyncCloseable,
    SessionCloseable,
    SpeechSynthesizer,
    StreamingSpeechSynthesizer,
)


class TTSSessionState:
    """Store text buffers, audio sequence counters, and active tasks by session."""

    def __init__(self) -> None:
        self._text_buffers: dict[str, str] = {}
        self._audio_sequences: dict[str, int] = {}
        self._active_tasks: dict[str, asyncio.Task[object]] = {}

    def text_buffer(self, session_id: str) -> str:
        """Return buffered assistant text for a session."""
        return self._text_buffers.get(session_id, "")

    def set_text_buffer(self, session_id: str, value: str) -> None:
        """Store non-empty residual text, removing empty buffers."""
        if value:
            self._text_buffers[session_id] = value
        else:
            self._text_buffers.pop(session_id, None)

    def audio_sequence(self, session_id: str, initial: int) -> int:
        """Return the next sequence counter, initializing it on first use."""
        return self._audio_sequences.setdefault(session_id, initial)

    def set_audio_sequence(self, session_id: str, sequence: int) -> None:
        """Persist the next audio sequence counter."""
        self._audio_sequences[session_id] = sequence

    def active_task(self, session_id: str) -> asyncio.Task[object] | None:
        """Return the currently registered synthesis task."""
        return self._active_tasks.get(session_id)

    def set_active_task(self, session_id: str, task: asyncio.Task[object]) -> None:
        """Register the task currently synthesizing audio for a session."""
        self._active_tasks[session_id] = task

    def clear_turn(self, session_id: str) -> None:
        """Clear buffered text and sequence state at a new user turn."""
        self._text_buffers.pop(session_id, None)
        self._audio_sequences.pop(session_id, None)

    def clear_session(self, session_id: str) -> None:
        """Clear non-task state after a session ends."""
        self.clear_turn(session_id)

    def clear_all(self) -> None:
        """Clear all state after processor shutdown."""
        self._text_buffers.clear()
        self._audio_sequences.clear()
        self._active_tasks.clear()

    def clear_active_task(self, session_id: str, task: asyncio.Task[object]) -> None:
        """Remove a task only when it is still the registered task."""
        if self._active_tasks.get(session_id) is task:
            self._active_tasks.pop(session_id, None)

    def active_session_ids(self) -> tuple[str, ...]:
        """Return sessions with registered synthesis tasks."""
        return tuple(self._active_tasks)


class TTSProcessor(Processor):
    """Synthesize sentence-sized text chunks as the model streams."""

    def __init__(
        self,
        synthesizer: SpeechSynthesizer,
        *,
        circuit: Circuit | None = None,
        max_chunk_chars: int = 180,
    ) -> None:
        if max_chunk_chars < 32:
            raise ValueError("max_chunk_chars must be at least 32")
        self._circuit = circuit or Circuit()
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

        context.speech.active = True
        buffered = self._session_state.text_buffer(session_id) + frame.text
        chunks, remainder = extract_text_chunks(
            buffered,
            final=frame.is_final,
            max_chunk_chars=self._max_chunk_chars,
            first=context.speech.samples == 0,
        )
        self._session_state.set_text_buffer(session_id, remainder)

        # A streaming LLM can finalize with empty text after all sentences aired.
        end = (
            (ControlFrame(session_id, frame.sequence, action="assistant_response_ended"),)
            if frame.is_final
            else ()
        )
        if not chunks:
            return end

        emitter = context.emit
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")
        next_sequence = self._session_state.audio_sequence(session_id, frame.sequence)

        task = asyncio.current_task()
        if task is None:
            raise RuntimeError("TTS processing requires an asyncio task")
        self._session_state.set_active_task(session_id, task)
        synthesis_started = monotonic()
        first_audio_at: float | None = None
        outcome = "success"
        labels = {"stage": "tts", "provider": type(self._synthesizer).__name__}
        wait = (
            context.metrics.histogram("runtime_provider_stream_wait_seconds", labels)
            if context.metrics
            else None
        )
        try:
            for text in chunks:
                before = context.speech.samples
                first_mark = len(context.speech.chunks)
                if hasattr(self._synthesizer, "stream_synthesize"):
                    synthesizer = cast(StreamingSpeechSynthesizer, self._synthesizer)

                    def open_stream(text=text, sequence=next_sequence):
                        if meter := context.usage.get("tts"):
                            meter.record(context.metrics, "tts", "characters", len(text))
                        return synthesizer.stream_synthesize(
                            text, session_id=frame.session_id, sequence=sequence
                        )

                    async with aclosing(
                        bounded_stream(
                            open_stream,
                            retry_first=True,
                            observe_wait=wait.observe if wait else None,
                            circuit=self._circuit,
                            seconds=5,
                        )
                    ) as audio_stream:
                        async for audio in audio_stream:
                            context.speech.align(text, before, audio.word_ends)
                            if not audio.data:
                                continue
                            emitted = AudioFrame(
                                session_id=audio.session_id,
                                sequence=next_sequence,
                                data=audio.data,
                                sample_rate=audio.sample_rate,
                                channels=audio.channels,
                            )
                            if first_audio_at is None:
                                first_audio_at = monotonic()
                            await emitter(emitted)
                            context.speech.record(
                                len(audio.data), audio.channels, audio.sample_rate
                            )
                            next_sequence += 1
                else:
                    if meter := context.usage.get("tts"):
                        meter.record(context.metrics, "tts", "characters", len(text))
                    async with asyncio.timeout(30):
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
                    await emitter(emitted)
                    context.speech.record(len(audio.data), audio.channels, audio.sample_rate)
                    next_sequence += 1
                if context.speech.samples == before:
                    raise RuntimeError("synthesis returned no audio")
                context.speech.finish_chunk(text, first_mark)
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            if context.metrics is not None:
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
        return end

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
