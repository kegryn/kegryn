"""OpenAI Responses API streaming language-model adapter."""

from __future__ import annotations

import json
from collections.abc import AsyncIterator, Sequence
from typing import cast

import httpx

from ...context.conversation import ModelMessage
from ..common import (
    ProviderDisconnected,
    ProviderError,
    RateLimited,
    iter_sse,
    raise_for_provider_error,
)
from ..contracts import ToolDefinition
from ..events import TextDelta, ToolCallEvent
from .client import create_client


class OpenAILanguageModel:
    """Stream text and function calls from the OpenAI Responses API."""

    def __init__(
        self,
        api_key: str,
        *,
        model: str,
        instructions: str | None = None,
        timeout: float = 60.0,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        if not model.strip():
            raise ValueError("OpenAI model must not be empty")
        self._model = model
        self._instructions = instructions
        self._client = client or create_client(api_key, timeout=timeout)
        self._client.headers.setdefault("Authorization", f"Bearer {api_key}")
        self._owns_client = client is None

    async def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
        tools: Sequence[ToolDefinition] = (),
        messages: Sequence[ModelMessage] = (),
    ) -> AsyncIterator[TextDelta | ToolCallEvent]:
        """Yield text deltas and normalized tool calls."""
        del session_id, agent_id
        if not prompt.strip():
            raise ValueError("prompt must not be empty")

        payload: dict[str, object] = {
            "model": self._model,
            "input": self._input(prompt, messages),
            "stream": True,
            "store": False,
        }
        if self._instructions:
            payload["instructions"] = self._instructions
        if tools:
            payload["tools"] = [
                {
                    "type": "function",
                    "name": tool.name,
                    "description": tool.description,
                    "parameters": dict(tool.parameters),
                }
                for tool in tools
            ]

        calls: dict[str, tuple[str, str]] = {}
        emitted: set[str] = set()
        try:
            async with self._client.stream("POST", "/responses", json=payload) as response:
                raise_for_provider_error(response)
                async for event in iter_sse(response):
                    event_type = event.get("type")
                    if event_type == "response.output_text.delta":
                        delta = event.get("delta")
                        if isinstance(delta, str) and delta:
                            yield TextDelta(delta)
                    elif event_type == "response.output_item.added":
                        item = event.get("item")
                        if isinstance(item, dict) and item.get("type") == "function_call":
                            call_id = str(item.get("call_id") or item.get("id") or "")
                            name = item.get("name")
                            if call_id and isinstance(name, str):
                                calls[call_id] = (name, str(item.get("arguments") or ""))
                    elif event_type == "response.function_call_arguments.delta":
                        call_id = event.get("call_id")
                        delta = event.get("delta")
                        if isinstance(call_id, str) and isinstance(delta, str):
                            name, arguments = calls.get(call_id, ("", ""))
                            calls[call_id] = (name, arguments + delta)
                    elif event_type == "response.output_item.done":
                        item = event.get("item")
                        if isinstance(item, dict) and item.get("type") == "function_call":
                            call_id = str(item.get("call_id") or item.get("id") or "")
                            if call_id and call_id not in emitted:
                                yield self._tool_call(item, call_id)
                                emitted.add(call_id)
                    elif event_type == "response.completed":
                        response_data = event.get("response", {})
                        output = (
                            response_data.get("output", [])
                            if isinstance(response_data, dict)
                            else []
                        )
                        if isinstance(output, list):
                            for item in output:
                                if isinstance(item, dict) and item.get("type") == "function_call":
                                    call_id = str(item.get("call_id") or item.get("id") or "")
                                    if call_id and call_id not in emitted:
                                        yield self._tool_call(item, call_id)
                                        emitted.add(call_id)
                        for call_id, (name, arguments) in calls.items():
                            if call_id not in emitted and name:
                                yield self._parse_tool_call(call_id, name, arguments)
                                emitted.add(call_id)
                        usage = (
                            response_data.get("usage") if isinstance(response_data, dict) else None
                        )
                        if not isinstance(usage, dict):
                            usage = {}
                        yield TextDelta.completed(
                            usage.get("input_tokens"), usage.get("output_tokens")
                        )
                        return
                    elif event_type == "response.incomplete":
                        raise ProviderError("OpenAI response incomplete")
                    elif event_type in ("response.failed", "error"):
                        details = event.get("response") or event
                        if not isinstance(details, dict):
                            raise ProviderError("OpenAI invalid error event")
                        error = details.get("error") or details
                        if not isinstance(error, dict):
                            raise ProviderError("OpenAI invalid error event")
                        if error.get("code") == "rate_limit_exceeded":
                            raise RateLimited("OpenAI rate limited")
                        if error.get("code") == "server_error":
                            raise ProviderDisconnected("OpenAI unavailable")
                        raise ProviderError("OpenAI response generation failed")
                raise ProviderDisconnected("OpenAI response truncated")
        except httpx.TransportError:
            raise ProviderDisconnected("provider transport unavailable") from None
        except httpx.HTTPError as error:
            raise ProviderError("OpenAI streaming request failed") from error

    @staticmethod
    def _input(prompt: str, messages: Sequence[ModelMessage]) -> str | list[dict[str, object]]:
        if not messages or len(messages) == 1:
            return prompt
        input_items: list[dict[str, object]] = []
        for message in messages:
            if message.role == "tool":
                input_items.append(
                    {
                        "type": "function_call_output",
                        "call_id": message.tool_call_id or "",
                        "output": message.content,
                    }
                )
            elif message.role == "assistant" and message.tool_calls:
                if message.content:
                    input_items.append({"role": "assistant", "content": message.content})
                input_items.extend(
                    {
                        "type": "function_call",
                        "call_id": call.call_id,
                        "name": call.name,
                        "arguments": json.dumps(dict(call.arguments), separators=(",", ":")),
                    }
                    for call in message.tool_calls
                )
            else:
                input_items.append({"role": message.role, "content": message.content})
        return input_items

    @classmethod
    def _tool_call(cls, item: dict[str, object], call_id: str) -> ToolCallEvent:
        name = item.get("name")
        arguments = item.get("arguments", "{}")
        if not isinstance(name, str):
            raise ProviderError("OpenAI returned a tool call without a function name")
        return cls._parse_tool_call(call_id, name, arguments)

    @staticmethod
    def _parse_tool_call(
        call_id: str,
        name: str,
        arguments: object,
    ) -> ToolCallEvent:
        if isinstance(arguments, str):
            try:
                parsed = json.loads(arguments or "{}")
            except json.JSONDecodeError as error:
                raise ProviderError("OpenAI returned invalid function arguments") from error
        else:
            parsed = arguments
        if not isinstance(parsed, dict):
            raise ProviderError("OpenAI function arguments must be a JSON object")
        return ToolCallEvent(call_id=call_id, name=name, arguments=cast(dict[str, object], parsed))

    async def generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> str:
        """Collect streamed text for the pipeline's string contract."""
        chunks = [
            event.text
            async for event in self.stream_generate(
                prompt,
                session_id=session_id,
                agent_id=agent_id,
            )
            if isinstance(event, TextDelta)
        ]
        return "".join(chunks)

    async def prewarm(self) -> None:
        await self._client.head("/models")

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
