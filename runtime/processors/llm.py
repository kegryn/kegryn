"""Ordered LLM generation with authorized tool execution and continuation."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator, Sequence
from contextlib import aclosing
from time import monotonic
from typing import cast

from ..context.conversation import ModelMessage, ModelToolCall
from ..context.history import prior_messages, remember
from ..execution.deadlines import bounded_stream
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..frames.tools import ToolCallFrame, ToolResultFrame
from ..pipeline.context import FrameEmitter, PipelineContext
from ..pipeline.processor import Processor
from ..privacy.processor import PIIAnonymizationProcessor, PrivacyProcessingError
from ..providers.contracts import (
    AsyncCloseable,
    LanguageModel,
    StreamingLanguageModel,
    ToolDefinition,
)
from ..providers.events import TextDelta, ToolCallEvent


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
        user = ModelMessage(role="user", content=prompt)
        messages = prior_messages(context.history, user)
        start = len(messages)
        messages.append(user)
        playback = context.playback
        baseline = playback.sent_samples if playback else 0
        speech = context.speech
        speech.reset()
        text = ""
        try:
            text = await self._continue(frame, context, emitter, tools, messages)
            if playback and speech.active:
                # At most one second of queued audio. A priority interruption
                # cancels this wait before flushing the remaining packets.
                async with asyncio.timeout(3):
                    await playback.outgoing.join()
        finally:
            turn = messages[start:]
            if speech.active:
                sent = playback.sent_samples - baseline if playback else None
                text = speech.spoken(sent)
            speech.reset()
            if text.strip():
                turn.append(ModelMessage("assistant", text))
            if len(turn) > 1:
                remember(context.history, tuple(turn))

    async def _continue(
        self,
        frame: TextFrame,
        context: PipelineContext,
        emitter: FrameEmitter,
        tools: tuple[ToolDefinition, ...],
        messages: list[ModelMessage],
    ) -> str:
        prompt = frame.text
        seen_calls: set[str] = set()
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
                return text
            if round_index >= self._max_tool_rounds:
                raise RuntimeError("language model exceeded the configured tool-call limit")
            if not tools:
                raise RuntimeError(
                    "language model requested tools but agent has no tools configured"
                )

            assistant_calls: list[ModelToolCall] = []
            results: list[ToolResultFrame] = []
            definitions = {tool.name: tool for tool in tools}
            try:
                for index, call in enumerate(calls):
                    definition = definitions.get(call.name)
                    if definition is None:
                        raise RuntimeError("language model requested an unconfigured tool")
                    task_id = f"{context.session_id}:{frame.sequence}:{round_index}:{index}"
                    provider_call_id = call.call_id or task_id
                    if provider_call_id in seen_calls:
                        raise RuntimeError("duplicate tool call ID")
                    seen_calls.add(provider_call_id)
                    arguments = (
                        await self._privacy.payload(call.arguments)
                        if self._privacy
                        else call.arguments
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
                        raise RuntimeError(
                            f"tool {definition.name!r} did not return a result frame"
                        )
                    if result.provider_call_id and result.provider_call_id != provider_call_id:
                        raise RuntimeError("tool result does not match call")
                    assistant_calls.append(
                        ModelToolCall(
                            call_id=provider_call_id,
                            name=definition.name,
                            arguments=arguments,
                        )
                    )
                    results.append(result)

            finally:
                # Preserve completed side effects if a later tool is interrupted.
                if results:
                    messages.append(
                        ModelMessage(role="assistant", tool_calls=tuple(assistant_calls))
                    )
                    messages.extend(
                        ModelMessage(
                            role="tool",
                            content=json.dumps(dict(result.result), separators=(",", ":")),
                            tool_call_id=call.call_id,
                            name=result.tool_name,
                        )
                        for call, result in zip(assistant_calls, results, strict=True)
                    )

        raise RuntimeError("tool continuation ended without a final assistant response")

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
