"""Audio output processor that forwards generated frames to a sink."""

from ..frames.audio import AudioFrame
from ..frames.base import Frame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import AudioOutput


class AudioOutputProcessor(Processor):
    """Deliver synthesized audio to the session's configured output callback."""

    def __init__(self, output: AudioOutput) -> None:
        self._output = output

    def set_output(self, output: AudioOutput) -> None:
        """Replace the transport sink before runtime startup."""
        self._output = output

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, AudioFrame):
            await self._output(frame)
        return (frame,)
