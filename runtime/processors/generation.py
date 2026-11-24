"""LLM response generation processor."""

from ..frames.base import Frame
from ..frames.text import TextFrame
from ..pipeline.context import PipelineContext
from .base import Processor
from .contracts import LanguageModel


class LLMGenerationProcessor(Processor):
    """Generate assistant text only from final user transcript frames."""

    def __init__(self, model: LanguageModel) -> None:
        self._model = model

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if not isinstance(frame, TextFrame):
            return (frame,)
        if frame.role != "user" or not frame.is_final:
            return (frame,)

        response = await self._model.generate(
            frame.text,
            session_id=context.session_id,
            agent_id=context.agent_id,
        )
        if not response.strip():
            return ()
        return (
            TextFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                text=response.strip(),
                is_final=True,
                role="assistant",
            ),
        )
