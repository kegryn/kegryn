"""Streaming text-to-speech processor for assistant response frames."""

from typing import cast

from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import SpeechSynthesizer, StreamingSpeechSynthesizer


class TTSProcessor(Processor):
    """Buffer LLM text deltas and emit audio chunks from the TTS provider."""

    def __init__(self, synthesizer: SpeechSynthesizer) -> None:
        self._synthesizer = synthesizer
        self._text_buffers: dict[str, list[str]] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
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
            synthesizer = cast(StreamingSpeechSynthesizer, self._synthesizer)
            audio_frames: list[AudioFrame] = []
            async for audio in synthesizer.stream_synthesize(
                text,
                session_id=frame.session_id,
                sequence=frame.sequence,
            ):
                audio_frames.append(audio)
            if not audio_frames:
                raise RuntimeError("speech synthesizer returned no audio")
            return tuple(audio_frames)

        return (
            await self._synthesizer.synthesize(
                text,
                session_id=frame.session_id,
                sequence=frame.sequence,
            ),
        )

    async def on_session_end(self, session_id: str) -> None:
        self._text_buffers.pop(session_id, None)

    async def close(self) -> None:
        self._text_buffers.clear()
