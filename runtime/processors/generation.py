"""Asynchronous LLM response generation processor."""

from __future__ import annotations

import asyncio
from typing import cast

from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..pipeline.context import FrameEmitter, PipelineContext
from .base import Processor
from .contracts import AsyncCloseable, LanguageModel, StreamingLanguageModel


class LLMGenerationProcessor(Processor):
    """Stream generated text without blocking the serialized audio lane."""

    def __init__(self, model: LanguageModel) -> None:
        self._model = model
        self._tasks: dict[str, asyncio.Task[None]] = {}

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame) and frame.action == "user_turn_started":
            await self._cancel_session(context.session_id)
            return (frame,)

        if not isinstance(frame, TextFrame):
            return (frame,)
        if frame.role != "user" or not frame.is_final:
            return (frame,)

        emitter = context.emit_from
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")
        previous = self._tasks.get(context.session_id)
        if previous is not None and not previous.done():
            previous.cancel()

        next_stage = context.processor_index + 1
        task = asyncio.create_task(
            self._generate(frame, context, emitter, next_stage),
            name=f"kegryn-llm-{context.session_id}",
        )
        self._tasks[context.session_id] = task
        task.add_done_callback(
            lambda completed, session_id=context.session_id: self._task_finished(
                session_id, completed
            )
        )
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

    def _task_finished(self, session_id: str, task: asyncio.Task[None]) -> None:
        if self._tasks.get(session_id) is task:
            self._tasks.pop(session_id, None)
        if not task.cancelled():
            task.exception()

    async def _cancel_session(self, session_id: str) -> None:
        task = self._tasks.pop(session_id, None)
        if task is not None and not task.done():
            task.cancel()
            await asyncio.gather(task, return_exceptions=True)

    async def on_session_end(self, session_id: str) -> None:
        await self._cancel_session(session_id)

    async def close(self) -> None:
        session_ids = tuple(self._tasks)
        await asyncio.gather(
            *(self._cancel_session(session_id) for session_id in session_ids)
        )
        if hasattr(self._model, "close"):
            await cast(AsyncCloseable, self._model).close()
