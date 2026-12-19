"""Ordered LLM generation with authorized tool execution and continuation."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator, Sequence
from contextlib import aclosing
from dataclasses import asdict
from time import monotonic
from typing import cast

from ..privacy.processor import PIIAnonymizationProcessor, PrivacyProcessingError
from .contracts import (
    AsyncCloseable,
    ControlFrame,
    Frame,
    FrameEmitter,
    LanguageModel,
    ModelMessage,
    ModelToolCall,
    PipelineContext,
    Processor,
    StreamingLanguageModel,
    TextDelta,
    TextFrame,
    ToolCallEvent,
    ToolCallFrame,
    ToolDefinition,
    ToolResultFrame,
)
from .deadlines import bounded_stream


class LLMGenerationProcessor(Processor):
    """Generate in the session lane and resume after each completed tool batch."""

    def __init__(
        self,
        model: LanguageModel,
        *,
        max_tool_rounds: int = 5,
        privacy: PIIAnonymizationProcessor | None = None,
    ) -> None:
        if max_tool_rounds < 1:
            raise ValueError("max_tool_rounds must be positive")
        self._model = model
        self._privacy = privacy
        self._max_tool_rounds = max_tool_rounds

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ControlFrame):
            return (frame,)
        if not isinstance(frame, TextFrame):
            return (frame,)
        if frame.role != "user" or not frame.is_final:
            return (frame,)

        emitter = context.emit
        if emitter is None:
            raise RuntimeError("pipeline context is not attached to a running pipeline")

        tools = self._configured_tools(context)
        await self._generate(frame, context, emitter, tools)
        return ()

    @staticmethod
    def _configured_tools(context: PipelineContext) -> tuple[ToolDefinition, ...]:
        configured = context.metadata.get("agent_tools", ())
        if not isinstance(configured, tuple):
            raise RuntimeError("agent_tools metadata must be a tuple")
        tools: list[ToolDefinition] = []
        for tool in configured:
            if not isinstance(tool, ToolDefinition):
                raise RuntimeError("agent_tools metadata must contain ToolDefinition values")
            tools.append(tool)
        return tuple(tools)

    async def _generate(
        self,
        frame: TextFrame,
        context: PipelineContext,
        emitter: FrameEmitter,
        tools: tuple[ToolDefinition, ...],
    ) -> None:
        # Provider construction owns system instructions. Only the transcript
        # belongs in the user message, including on tool continuations.
        prompt = frame.text
        messages = [message for _, turn in context.history for message in turn]
        start = len(messages)
        messages.append(ModelMessage(role="user", content=prompt))

        for round_index in range(self._max_tool_rounds + 1):
            text, calls = await self._stream_model(
                prompt,
                context,
                frame,
                emitter,
                tools,
                tuple(messages),
            )
            if not calls:
                if text.strip() and hasattr(self._model, "stream_generate"):
                    messages.append(ModelMessage(role="assistant", content=text))
                    self._remember(context, tuple(messages[start:]))
                return
            if round_index >= self._max_tool_rounds:
                raise RuntimeError("language model exceeded the configured tool-call limit")
            if not tools:
                raise RuntimeError(
                    "language model requested tools but agent has no tools configured"
                )

            assistant_calls: list[ModelToolCall] = []
            results: list[ToolResultFrame] = []
            definitions = {tool.name: tool for tool in tools}
            for index, call in enumerate(calls):
                definition = definitions.get(call.name)
                if definition is None:
                    raise RuntimeError("language model requested an unconfigured tool")
                task_id = f"{context.session_id}:{frame.sequence}:{round_index}:{index}"
                provider_call_id = call.call_id or task_id
                arguments = (
                    await self._privacy.payload(call.arguments) if self._privacy else call.arguments
                )
                tool_frame = ToolCallFrame(
                    session_id=frame.session_id,
                    sequence=frame.sequence,
                    task_id=task_id,
                    tool_name=definition.name,
                    operation=definition.operation,
                    arguments=arguments,
                    provider_call_id=provider_call_id,
                )
                downstream = await emitter(tool_frame)
                result = next(
                    (
                        item
                        for item in downstream
                        if isinstance(item, ToolResultFrame) and item.task_id == task_id
                    ),
                    None,
                )
                if result is None:
                    raise RuntimeError(f"tool {definition.name!r} did not return a result frame")
                assistant_calls.append(
                    ModelToolCall(
                        call_id=provider_call_id,
                        name=definition.name,
                        arguments=arguments,
                    )
                )
                results.append(result)

            messages.append(
                ModelMessage(role="assistant", content=text, tool_calls=tuple(assistant_calls))
            )
            messages.extend(
                ModelMessage(
                    role="tool",
                    content=json.dumps(dict(result.result), separators=(",", ":")),
                    tool_call_id=result.provider_call_id or result.task_id,
                    name=result.tool_name,
                )
                for result in results
            )

        raise RuntimeError("tool continuation ended without a final assistant response")

    @staticmethod
    def _remember(context: PipelineContext, turn: tuple[ModelMessage, ...]) -> None:
        """Retain a contiguous suffix of complete turns, including tool exchanges."""
        size = len(json.dumps([asdict(message) for message in turn], ensure_ascii=False).encode())
        history = context.history
        history.append((size, turn))
        while len(history) > 8 or sum(length for length, _ in history) > 32_768:
            history.pop(0)

    async def _stream_model(
        self,
        prompt: str,
        context: PipelineContext,
        frame: TextFrame,
        emitter: FrameEmitter,
        tools: tuple[ToolDefinition, ...],
        messages: Sequence[ModelMessage],
    ) -> tuple[str, tuple[ToolCallEvent, ...]]:
        if not hasattr(self._model, "stream_generate"):
            if tools:
                raise RuntimeError("tool-enabled agents require a streaming model adapter")
            async with asyncio.timeout(30):
                response = await self._model.generate(
                    prompt,
                    session_id=context.session_id,
                    agent_id=context.agent_id,
                )
            if self._privacy:
                response = await self._privacy.sanitize(response)
            if response.strip():
                await emitter(
                    TextFrame(
                        session_id=frame.session_id,
                        sequence=frame.sequence,
                        text=response.strip(),
                        is_final=True,
                        role="assistant",
                    ),
                )
            return response, ()

        model = cast(StreamingLanguageModel, self._model)
        text_parts: list[str] = []
        text_size = 0
        calls: list[ToolCallEvent] = []

        def open_stream() -> AsyncIterator[TextDelta | ToolCallEvent]:
            if tools or len(messages) > 1:
                return model.stream_generate(
                    prompt,
                    session_id=context.session_id,
                    agent_id=context.agent_id,
                    tools=tools,
                    messages=messages,
                )
            return model.stream_generate(
                prompt,
                session_id=context.session_id,
                agent_id=context.agent_id,
            )

        generation_started = monotonic()
        first_output_at: float | None = None
        outcome = "success"
        try:
            async with aclosing(bounded_stream(open_stream, retry_first=not tools)) as stream:
                async for event in stream:
                    if isinstance(event, ToolCallEvent):
                        if first_output_at is None:
                            first_output_at = monotonic()
                        calls.append(event)
                        continue
                    if event.text:
                        if first_output_at is None:
                            first_output_at = monotonic()
                        text_parts.append(event.text)
                        if self._privacy:
                            # A credential may span arbitrary provider deltas.
                            text_size += len(event.text)
                            if text_size > self._privacy.MAX_TEXT:
                                raise PrivacyProcessingError("model reply exceeds privacy limit")
                        else:
                            await emitter(
                                TextFrame(
                                    frame.session_id, frame.sequence, event.text, False, "assistant"
                                )
                            )
                    if event.is_final:
                        break
                else:
                    raise RuntimeError("language model stream ended without a final event")
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            if context.metrics is not None:
                labels = {"stage": "llm", "provider": type(self._model).__name__}
                context.metrics.counter(
                    "runtime_provider_requests_total", {**labels, "outcome": outcome}
                ).increment()
                context.metrics.histogram("runtime_provider_request_seconds", labels).observe(
                    monotonic() - generation_started
                )
                if first_output_at is not None:
                    context.metrics.histogram(
                        "runtime_provider_time_to_first_output_seconds", labels
                    ).observe(first_output_at - generation_started)
        text = "".join(text_parts)
        if self._privacy and text:
            text = await self._privacy.sanitize(text)
        if not calls:
            await emitter(
                TextFrame(
                    session_id=frame.session_id,
                    sequence=frame.sequence,
                    text=text if self._privacy else "",
                    is_final=True,
                    role="assistant",
                ),
            )
        return text, tuple(calls)

    async def on_session_end(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        if hasattr(self._model, "close"):
            await cast(AsyncCloseable, self._model).close()
