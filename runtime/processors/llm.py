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
from ..execution.deadlines import Circuit, bounded_stream
from ..frames.base import Frame
from ..frames.control import ControlFrame
from ..frames.text import TextFrame
from ..frames.tools import ToolCallFrame, ToolReadBatch, ToolResultFrame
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
from .tools import MAX_PARALLEL_READS, InterruptedTool

MAX_ROUND_CALLS = 8
MAX_TURN_CALLS = 16


class LLMGenerationProcessor(Processor):
    """Generate in the session lane and resume after each completed tool batch."""

    def __init__(
        self,
        model: LanguageModel,
        *,
        circuit: Circuit | None = None,
        max_tool_rounds: int = 5,
        privacy: PIIAnonymizationProcessor | None = None,
    ) -> None:
        if max_tool_rounds < 1:
            raise ValueError("max_tool_rounds must be positive")
        self._circuit = circuit or Circuit()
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

            if len(seen_calls) + len(calls) > MAX_TURN_CALLS:
                raise RuntimeError("language model exceeded the per-turn tool limit")
            definitions = {tool.name: tool for tool in tools}
            requests = []
            for index, call in enumerate(calls):
                definition = definitions.get(call.name)
                if definition is None:
                    raise RuntimeError("language model requested an unconfigured tool")
                task_id = f"{context.session_id}:{frame.sequence}:{round_index}:{index}"
                provider_id = call.call_id or task_id
                if provider_id in seen_calls:
                    raise RuntimeError("duplicate tool call ID")
                seen_calls.add(provider_id)
                arguments = (
                    await self._privacy.payload(call.arguments) if self._privacy else call.arguments
                )
                requests.append(
                    ToolCallFrame(
                        frame.session_id,
                        frame.sequence,
                        task_id,
                        definition.name,
                        definition.operation,
                        arguments,
                        provider_id,
                    )
                )
            await self._dispatch(requests, emitter, messages)

        raise RuntimeError("tool continuation ended without a final assistant response")

    @staticmethod
    async def _dispatch(
        requests: list[ToolCallFrame], emitter: FrameEmitter, messages: list[ModelMessage]
    ) -> None:
        """Batch adjacent reads. Writes are barriers in both directions."""
        completed: list[ModelToolCall] = []
        results: list[ModelMessage] = []
        index = 0
        try:
            while index < len(requests):
                first = requests[index]
                stop = index + 1
                if first.operation == "read":
                    while (
                        stop < min(len(requests), index + MAX_PARALLEL_READS)
                        and requests[stop].operation == "read"
                    ):
                        stop += 1
                batch = requests[index:stop]
                outgoing = (
                    first
                    if len(batch) == 1
                    else ToolReadBatch(first.session_id, first.sequence, tuple(batch))
                )
                try:
                    downstream = await emitter(outgoing)
                except InterruptedTool as interrupted:
                    downstream = (interrupted.result,)
                    cancelled = True
                else:
                    cancelled = False
                replies = [item for item in downstream if isinstance(item, ToolResultFrame)]
                if len(replies) != len(batch):
                    raise RuntimeError("tool result count does not match requests")
                for call, result in zip(batch, replies, strict=True):
                    if (
                        result.task_id != call.task_id
                        or result.tool_name != call.tool_name
                        or result.session_id != call.session_id
                        or result.sequence != call.sequence
                        or result.provider_call_id
                        and result.provider_call_id != call.provider_call_id
                    ):
                        raise RuntimeError("tool result does not match call")
                    results.append(
                        ModelMessage(
                            role="tool",
                            content=json.dumps(dict(result.result), separators=(",", ":")),
                            tool_call_id=call.provider_call_id,
                            name=call.tool_name,
                        )
                    )
                    completed.append(
                        ModelToolCall(call.provider_call_id, call.tool_name, call.arguments)
                    )
                if cancelled:
                    raise asyncio.CancelledError
                index = stop
        finally:
            if completed:
                messages.append(ModelMessage(role="assistant", tool_calls=tuple(completed)))
                messages.extend(results)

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
        labels = {"stage": "llm", "provider": type(self._model).__name__}
        wait = (
            context.metrics.histogram("runtime_provider_stream_wait_seconds", labels)
            if context.metrics
            else None
        )
        try:
            async with aclosing(
                bounded_stream(
                    open_stream,
                    retry_first=not tools,
                    observe_wait=wait.observe if wait else None,
                    circuit=self._circuit,
                )
            ) as stream:
                async for event in stream:
                    if isinstance(event, ToolCallEvent):
                        if first_output_at is None:
                            first_output_at = monotonic()
                        if len(calls) >= MAX_ROUND_CALLS:
                            raise RuntimeError("language model exceeded the tool batch limit")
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
                        if meter := context.usage.get("llm"):
                            for unit, amount in (
                                ("input_tokens", event.input_tokens),
                                ("output_tokens", event.output_tokens),
                            ):
                                if amount is not None:
                                    meter.record(context.metrics, "llm", unit, amount)
                                elif context.metrics:
                                    context.metrics.counter(
                                        "runtime_provider_missing_usage_total",
                                        {"provider": meter.provider, "unit": unit},
                                    ).increment()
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
