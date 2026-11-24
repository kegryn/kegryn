"""OpenAI Responses API streaming language-model adapter."""

from __future__ import annotations

from collections.abc import AsyncIterator

import httpx

from ..common import ProviderError, iter_sse, raise_for_provider_error
from ..events import TextDelta
from .client import create_client


class OpenAILanguageModel:
    """Stream text deltas from the OpenAI Responses API."""

    def __init__(
        self,
        api_key: str,
        *,
        model: str = "gpt-5.5",
        instructions: str | None = None,
        timeout: float = 60.0,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        if not model.strip():
            raise ValueError("OpenAI model must not be empty")
        self._model = model
        self._instructions = instructions
        self._client = client or create_client(api_key, timeout=timeout)
        self._owns_client = client is None

    async def stream_generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> AsyncIterator[TextDelta]:
        """Yield incremental text deltas for one user turn."""
        del session_id, agent_id
        if not prompt.strip():
            raise ValueError("prompt must not be empty")
        payload: dict[str, object] = {
            "model": self._model,
            "input": prompt,
            "stream": True,
            "store": False,
        }
        if self._instructions:
            payload["instructions"] = self._instructions

        try:
            async with self._client.stream("POST", "/responses", json=payload) as response:
                await raise_for_provider_error(response)
                async for event in iter_sse(response):
                    event_type = event.get("type")
                    if event_type == "response.output_text.delta":
                        delta = event.get("delta")
                        if isinstance(delta, str) and delta:
                            yield TextDelta(delta)
                    elif event_type == "response.failed":
                        raise ProviderError("OpenAI response generation failed")
                    elif event_type == "response.completed":
                        yield TextDelta("", is_final=True)
        except httpx.HTTPError as error:
            raise ProviderError("OpenAI streaming request failed") from error

    async def generate(
        self,
        prompt: str,
        *,
        session_id: str,
        agent_id: str,
    ) -> str:
        """Collect streamed deltas for the pipeline's string contract."""
        chunks: list[str] = []
        async for event in self.stream_generate(
            prompt,
            session_id=session_id,
            agent_id=agent_id,
        ):
            chunks.append(event.text)
        return "".join(chunks)

    async def close(self) -> None:
        """Close the HTTP client when this adapter created it."""
        if self._owns_client:
            await self._client.aclose()
