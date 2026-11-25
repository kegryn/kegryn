"""Audio output processor that forwards generated frames to a sink."""

from ..frames.audio import AudioFrame
from ..frames.control import ControlFrame
from ..frames.base import Frame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import AudioOutput


class AudioOutputProcessor(Processor):
    """Deliver synthesized audio to the session's configured output callback."""

    def __init__(self, output: AudioOutput) -> None:
        self._output = output

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            flush = context.metadata.get("audio_output_flush")
            if callable(flush):
                await flush(context.session_id)
        if isinstance(frame, AudioFrame):
            output = context.metadata.get("audio_output", self._output)
            if not callable(output):
                raise TypeError("session audio_output must be an async callable")
            await output(frame)
        return (frame,)
