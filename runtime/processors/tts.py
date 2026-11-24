"""Streaming text-to-speech processor for assistant response frames."""

from typing import cast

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
    """Buffer LLM text deltas and forward synthesized audio as it arrives."""

    def __init__(self, synthesizer: SpeechSynthesizer) -> None:
        self._synthesizer = synthesizer
        self._text_buffers: dict[str, list[str]] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            self._text_buffers.pop(context.session_id, None)
            return (frame,)
        if not isinstance(frame, TextFrame) or frame.role != "assistant":
            return (frame,)

        buffer = self._text_buffers.setdefault(context.session_id, [])
        if frame.text:
            buffer.append(frame.text)
        if not frame.is_final:
            return ()

        self._text_buffers.pop(context.session_id, None)
        text = "".join(buffer).strip()
        if not text:
            return ()

        if hasattr(self._synthesizer, "stream_synthesize"):
            emitter = context.emit_from
            if emitter is None:
                raise RuntimeError("pipeline context is not attached to a running pipeline")
            synthesizer = cast(StreamingSpeechSynthesizer, self._synthesizer)
            next_stage = context.processor_index + 1
            async for audio in synthesizer.stream_synthesize(
                text,
                session_id=frame.session_id,
                sequence=frame.sequence,
            ):
                await emitter(audio, next_stage)
            return ()

        return (
            await self._synthesizer.synthesize(
                text,
                session_id=frame.session_id,
                sequence=frame.sequence,
            ),
        )

    async def on_session_end(self, session_id: str) -> None:
        self._text_buffers.pop(session_id, None)
        if hasattr(self._synthesizer, "close_session"):
            await cast(SessionCloseable, self._synthesizer).close_session(session_id)

    async def close(self) -> None:
        self._text_buffers.clear()
        if hasattr(self._synthesizer, "close"):
            await cast(AsyncCloseable, self._synthesizer).close()
