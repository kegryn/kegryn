from __future__ import annotations

import asyncio
from time import monotonic

from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..pipeline.context import PipelineContext
from ..pipeline.processor import Processor
from ..providers.contracts import (
    AudioOutput,
)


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
