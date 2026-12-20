"""Google Gemini streaming language-model adapter."""

from __future__ import annotations

import json
from collections.abc import AsyncIterator, Sequence
from typing import cast

import httpx

from ...context.conversation import ModelMessage
from ..common import (
    ProviderDisconnected,
    ProviderError,
    iter_sse,
    raise_for_provider_error,
    status_error,
)
from ..contracts import ToolDefinition
from ..events import TextDelta, ToolCallEvent
from .client import GeminiConfig


class GeminiLanguageModel:
    """Stream text and function calls from Gemini."""

    def __init__(
        self,
        config: GeminiConfig,
        *,
        system_instruction: str | None = None,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        self._config = config
        self._system_instruction = system_instruction
        self._client = client or httpx.AsyncClient(
            base_url=config.base_url.rstrip("/"),
            headers={"x-goog-api-key": config.api_key},
            limits=httpx.Limits(
                max_connections=2, max_keepalive_connections=1, keepalive_expiry=45
            ),
            timeout=httpx.Timeout(config.timeout, connect=min(config.timeout, 10.0)),
        )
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
        """Yield text deltas and normalized Gemini function calls."""
        del session_id, agent_id
        if not prompt.strip():
            raise ValueError("prompt must not be empty")

        payload: dict[str, object] = {"contents": self._contents(prompt, messages)}
        if self._system_instruction:
            payload["systemInstruction"] = {"parts": [{"text": self._system_instruction}]}
        if tools:
            payload["tools"] = [
                {
                    "functionDeclarations": [
                        {
                            "name": tool.name,
                            "description": tool.description,
                            "parameters": dict(tool.parameters),
                        }
                        for tool in tools
                    ]
                }
            ]

        calls: dict[str, ToolCallEvent] = {}
        try:
            url = f"/v1beta/models/{self._config.model}:streamGenerateContent"
            async with self._client.stream(
                "POST",
                url,
                params={"alt": "sse"},
                json=payload,
            ) as response:
                raise_for_provider_error(response)
                usage = {}
                finished = False
                async for event in iter_sse(response):
                    if isinstance(event.get("usageMetadata"), dict):
                        usage.update(event["usageMetadata"])
                    if "error" in event:
                        error = event["error"]
                        if isinstance(error, dict) and isinstance(error.get("code"), int):
                            raise status_error(error["code"])
                        raise ProviderError("Gemini generation failed")
                    if event.get("promptFeedback", {}).get("blockReason"):
                        raise ProviderError("Gemini rejected prompt")
                    candidates = event.get("candidates", [])
                    if not isinstance(candidates, list):
                        continue
                    for candidate_index, candidate in enumerate(candidates):
                        reason = candidate.get("finishReason")
                        if reason and reason != "STOP":
                            raise ProviderError("Gemini generation incomplete")
                        finished |= reason == "STOP"
                        content = candidate.get("content", {})
                        parts = content.get("parts", [])
                        if not isinstance(parts, list):
                            continue
                        for part_index, part in enumerate(parts):
                            text = part.get("text")
                            if isinstance(text, str) and text:
                                yield TextDelta(text)
                            function_call = part.get("functionCall")
                            if isinstance(function_call, dict):
                                name = function_call.get("name")
                                arguments = function_call.get("args", {})
                                if not isinstance(name, str) or not isinstance(arguments, dict):
                                    raise ProviderError("Gemini returned an invalid function call")
                                call_id = str(
                                    function_call.get("id")
                                    or f"{name}-{candidate_index}-{part_index}"
                                )
                                calls[call_id] = ToolCallEvent(
                                    call_id=call_id,
                                    name=name,
                                    arguments=cast(dict[str, object], arguments),
                                )
                if not finished:
                    raise ProviderDisconnected("Gemini stream ended before completion")
                for call in calls.values():
                    yield call
                output = usage.get("candidatesTokenCount")
                thoughts = usage.get("thoughtsTokenCount", 0)
                if type(output) is int and type(thoughts) is int:
                    output += thoughts
                yield TextDelta.completed(usage.get("promptTokenCount"), output)
        except httpx.TransportError:
            raise ProviderDisconnected("provider transport unavailable") from None
        except httpx.HTTPError as error:
            raise ProviderError("Gemini streaming request failed") from error

    @staticmethod
    def _contents(prompt: str, messages: Sequence[ModelMessage]) -> list[dict[str, object]]:
        if not messages or len(messages) == 1:
            return [{"role": "user", "parts": [{"text": prompt}]}]
        contents: list[dict[str, object]] = []
        for message in messages:
            if message.role == "tool":
                contents.append(
                    {
                        "role": "user",
                        "parts": [
                            {
                                "functionResponse": {
                                    "name": message.name or "",
                                    "response": json.loads(message.content or "{}"),
                                    "id": message.tool_call_id or "",
                                }
                            }
                        ],
                    }
                )
            elif message.role == "assistant" and message.tool_calls:
                parts: list[dict[str, object]] = []
                if message.content:
                    parts.append({"text": message.content})
                parts.extend(
                    {
                        "functionCall": {
                            "name": call.name,
                            "args": dict(call.arguments),
                            "id": call.call_id,
                        }
                    }
                    for call in message.tool_calls
                )
                contents.append({"role": "model", "parts": parts})
            else:
                role = "model" if message.role == "assistant" else "user"
                contents.append({"role": role, "parts": [{"text": message.content}]})
        return contents

    async def generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> str:
        """Collect streamed text for the pipeline's string contract."""
        parts = [
            event.text
            async for event in self.stream_generate(
                prompt,
                session_id=session_id,
                agent_id=agent_id,
            )
            if isinstance(event, TextDelta)
        ]
        return "".join(parts)

    async def prewarm(self) -> None:
        await self._client.head("/v1beta/models")

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
