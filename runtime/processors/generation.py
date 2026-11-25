"""Ordered LLM response generation processor."""

from __future__ import annotations

from typing import cast

from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..pipeline.context import FrameEmitter, PipelineContext
from .base import Processor
from .contracts import AsyncCloseable, LanguageModel, StreamingLanguageModel


class LLMGenerationProcessor(Processor):
    """Generate within the session lane so later frames cannot overtake a response."""

    def __init__(self, model: LanguageModel) -> None:
        self._model = model

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame):
            return (frame,)
        if not isinstance(frame, TextFrame):
            return (frame,)
        if frame.role != "user" or not frame.is_final:
            return (frame,)

        emitter = context.emit_from
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")

        await self._generate(frame, context, emitter, context.processor_index + 1)
        return ()

    async def _generate(
        self,
        frame: TextFrame,
        context: PipelineContext,
        emitter: FrameEmitter,
        next_stage: int,
    ) -> None:
        instructions = context.metadata.get("agent_instructions", "")
        prompt = f"{instructions}\n\n{frame.text}" if instructions else frame.text
        if hasattr(self._model, "stream_generate"):
            model = cast(StreamingLanguageModel, self._model)
            async for delta in model.stream_generate(
                prompt,
                session_id=context.session_id,
                agent_id=context.agent_id,
            ):
                if delta.text:
                    await emitter(
                        TextFrame(
                            session_id=frame.session_id,
                            sequence=frame.sequence,
                            text=delta.text,
                            is_final=False,
                            role="assistant",
                        ),
                        next_stage,
                    )
                if delta.is_final:
                    break
            await emitter(
                TextFrame(
                    session_id=frame.session_id,
                    sequence=frame.sequence,
                    text="",
                    is_final=True,
                    role="assistant",
                ),
                next_stage,
            )
            return

        response = await self._model.generate(
            prompt,
            session_id=context.session_id,
            agent_id=context.agent_id,
        )
        if response.strip():
            await emitter(
                TextFrame(
                    session_id=frame.session_id,
                    sequence=frame.sequence,
                    text=response.strip(),
                    is_final=True,
                    role="assistant",
                ),
                next_stage,
            )

    async def on_session_end(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        if hasattr(self._model, "close"):
            await cast(AsyncCloseable, self._model).close()
