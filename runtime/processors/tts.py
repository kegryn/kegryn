"""Text-to-speech processor for assistant response frames."""

from ..frames.base import Frame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import SpeechSynthesizer


class TTSProcessor(Processor):
    """Convert assistant text frames into transport-ready audio frames."""

    def __init__(self, synthesizer: SpeechSynthesizer) -> None:
        self._synthesizer = synthesizer

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, TextFrame) or frame.role != "assistant":
            return (frame,)
        return (
            await self._synthesizer.synthesize(
                frame.text,
                session_id=context.session_id,
                sequence=frame.sequence,
            ),
        )
