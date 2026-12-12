"""Coordinate normalized audio ingress and session frame dispatch."""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable
from time import monotonic

from ..frames.audio import AudioFrame
from ..frames.control import ControlFrame
from ..telemetry.metrics import MetricRegistry
from ..turns.coordinator import TurnCoordinator
from .input import AudioInput, AudioInputChunk, AudioQueue

LOGGER = logging.getLogger(__name__)

SessionActive = Callable[[str], Awaitable[bool]]
ProcessNextFrame = Callable[[str, Callable[[int], AudioFrame | ControlFrame]], Awaitable[object]]


class AudioIngress:
    """Own raw audio consumption, preprocessing, and normalized frame dispatch."""

    def __init__(
        self,
        audio_input: AudioInput,
        metrics: MetricRegistry,
        *,
        session_active: SessionActive,
        process_next_frame: ProcessNextFrame,
        turn_coordinator: TurnCoordinator,
    ) -> None:
        audio_input.bind_sessions(metrics)
        self._input = audio_input
        self._session_active = session_active
        self._process_next_frame = process_next_frame
        self._turn_coordinator = turn_coordinator
        self._failed = metrics.counter("runtime_audio_ingress_failures_total")
        self._chunks = metrics.counter("runtime_audio_ingress_chunks_total")
        self._processing = metrics.histogram("runtime_audio_processing_seconds")
        self._discarded = metrics.counter("runtime_audio_discarded_chunks_total")

        self._tasks: dict[str, asyncio.Task[None]] = {}

    def add_session(self, session_id: str) -> None:
        queue = self._input.open_session(session_id)
        self._tasks[session_id] = asyncio.create_task(self._run(queue), name=f"audio-{session_id}")

    async def _run(self, queue: AudioQueue) -> None:
        """Consume raw chunks until the owning runtime cancels this task."""
        while True:
            chunk = await queue.get()
            try:
                await self._process_chunk(chunk)
            except Exception as error:
                self._failed.increment()
                self._discarded.increment()
                LOGGER.warning(
                    "audio ingress discarded a chunk after processing failure",
                    extra={
                        "session_id": chunk.session_id,
                        "error_type": type(error).__name__,
                    },
                )
            finally:
                queue.chunks.task_done()

    async def remove_session(self, session_id: str) -> None:
        """Release processor and turn-coordination state for a closed session."""
        self._input.close_session(session_id)
        task = self._tasks.pop(session_id, None)
        if task:
            task.cancel()
            await asyncio.gather(task, return_exceptions=True)
        await self._turn_coordinator.remove_session(session_id)
        await self._input.processor.remove_session(session_id)

    async def stop_accepting(self) -> None:
        """Close the raw queue and account for chunks discarded during shutdown."""
        await self._input.close()
        tasks = tuple(self._tasks.values())
        self._tasks.clear()
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)

    async def close(self) -> None:
        """Close the audio processor and turn coordinator."""
        await self._input.processor.close()
        await self._turn_coordinator.close()

    async def _process_chunk(self, chunk: AudioInputChunk) -> None:
        session_id = chunk.session_id
        if not await self._session_active(session_id):
            self._discarded.increment()
            return

        audio_started = monotonic()
        result = await self._input.processor.process(session_id, chunk.data)
        self._chunks.increment()
        self._processing.observe(monotonic() - audio_started)

        completed_turns = await self._turn_coordinator.process(
            session_id,
            result.vad,
            result.sample_rate,
            speech_started=chunk.speech_started,
            defer_turn_end=True,
        )

        await self._process_next_frame(
            session_id,
            lambda sequence: AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=result.pcm,
                sample_rate=result.sample_rate,
                channels=result.channels,
            ),
        )

        if completed_turns:
            await self._turn_coordinator.dispatch_turn_ends(session_id, completed_turns)
