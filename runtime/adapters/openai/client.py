"""OpenAI HTTP client configuration."""

from httpx import AsyncClient, Timeout

from ..common import ProviderConfig, create_http_client


def create_client(api_key: str, *, timeout: float = 30.0) -> AsyncClient:
    """Create an authenticated OpenAI API client."""
    return create_http_client(
        ProviderConfig(
            api_key=api_key,
            base_url="https://api.openai.com/v1",
            timeout=timeout,
        )
    )
