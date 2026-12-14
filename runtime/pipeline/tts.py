"""Sentence-aware text chunking for incremental speech synthesis."""

from __future__ import annotations

import asyncio
from contextlib import aclosing
from time import monotonic
from typing import cast

from .contracts import (
    AsyncCloseable,
    AudioFrame,
    AudioOutput,
    ControlFrame,
    Frame,
    PipelineContext,
    Processor,
    SessionCloseable,
    SpeechSynthesizer,
    StreamingSpeechSynthesizer,
    TextFrame,
)
from .deadlines import bounded_stream


def extract_text_chunks(
    text: str,
    *,
    final: bool,
    max_chunk_chars: int,
) -> tuple[tuple[str, ...], str]:
    """Split text at sentence boundaries and bound chunks without losing text."""
    chunks: list[str] = []
    remaining = text

    while remaining:
        boundary = next(
            (
                index + 1
                for index, character in enumerate(remaining)
                if character in ".!?;:"
                and (index + 1 == len(remaining) or remaining[index + 1].isspace())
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
            split_at = remaining.rfind(" ", 0, max_chunk_chars)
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
        try:
            for text in chunks:
                if hasattr(self._synthesizer, "stream_synthesize"):
                    synthesizer = cast(StreamingSpeechSynthesizer, self._synthesizer)
                    stream = synthesizer.stream_synthesize(
                        text,
                        session_id=frame.session_id,
                        sequence=next_sequence,
                    )
                    async with aclosing(
                        bounded_stream(lambda stream=stream: stream)
                    ) as audio_stream:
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
                            await emitter(emitted)
                            next_sequence += 1
                else:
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


class AudioOutputProcessor(Processor):
    """Deliver synthesized audio to the session's configured output callback."""

    def __init__(self, output: AudioOutput) -> None:
        self._output = output

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            flush = context.metadata.get("audio_output_flush")
            if callable(flush):
                await flush(context.session_id)
        if isinstance(frame, ControlFrame) and frame.action == "assistant_response_ended":
            finish = context.metadata.get("audio_output_finish")
            if callable(finish):
                await finish(context.session_id)
            return ()
        if isinstance(frame, AudioFrame):
            output = context.metadata.get("audio_output", self._output)
            if not callable(output):
                raise TypeError("session audio_output must be an async callable")
            started_at = monotonic()
            outcome = "success"
            try:
                await output(frame)
            except asyncio.CancelledError:
                outcome = "cancelled"
                raise
            except Exception:
                outcome = "error"
                raise
            finally:
                if context.metrics is not None:
                    context.metrics.counter(
                        "runtime_audio_output_frames_total", {"outcome": outcome}
                    ).increment()
                    context.metrics.histogram("runtime_audio_output_delivery_seconds").observe(
                        monotonic() - started_at
                    )
        return (frame,)
