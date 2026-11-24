"""Google Gemini streaming language-model adapter."""

from __future__ import annotations

from collections.abc import AsyncIterator

import httpx

from ..common import ProviderError, iter_sse, raise_for_provider_error
from ..events import TextDelta
from .client import GeminiConfig


class GeminiLanguageModel:
    """Stream generated text from Gemini's streamGenerateContent endpoint."""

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
            timeout=httpx.Timeout(config.timeout, connect=min(config.timeout, 10.0)),
        )
        self._owns_client = client is None

    async def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> AsyncIterator[TextDelta]:
        """Yield incremental text from Gemini."""
        del session_id, agent_id
        if not prompt.strip():
            raise ValueError("prompt must not be empty")
        payload: dict[str, object] = {
            "contents": [{"role": "user", "parts": [{"text": prompt}]}]
        }
        if self._system_instruction:
            payload["systemInstruction"] = {
                "parts": [{"text": self._system_instruction}]
            }
        url = f"/v1beta/models/{self._config.model}:streamGenerateContent"
        try:
            async with self._client.stream(
                "POST",
                url,
                params={"alt": "sse"},
                json=payload,
            ) as response:
                await raise_for_provider_error(response)
                async for event in iter_sse(response):
                    candidates = event.get("candidates", [])
                    if not isinstance(candidates, list):
                        continue
                    for candidate in candidates:
                        content = candidate.get("content", {})
                        parts = content.get("parts", [])
                        if not isinstance(parts, list):
                            continue
                        for part in parts:
                            text = part.get("text")
                            if isinstance(text, str) and text:
                                yield TextDelta(text)
                yield TextDelta("", is_final=True)
        except httpx.HTTPError as error:
            raise ProviderError("Gemini streaming request failed") from error

    async def generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> str:
        """Collect streamed text for the pipeline's string contract."""
        parts: list[str] = []
        async for delta in self.stream_generate(
            prompt,
            session_id=session_id,
            agent_id=agent_id,
        ):
            parts.append(delta.text)
        return "".join(parts)

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
