"""Cartesia WebSocket text-to-speech configuration."""

from dataclasses import dataclass, field


@dataclass(frozen=True, slots=True)
class CartesiaConfig:
    """Credentials and defaults for Cartesia streaming synthesis."""

    api_key: str = field(repr=False)
    model_id: str = "sonic-3"
    base_url: str = "wss://api.cartesia.ai"
    api_version: str = "2025-04-16"
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip() or not self.model_id.strip():
            raise ValueError("Cartesia API key and model ID must not be empty")
        if not self.base_url.startswith("wss://"):
            raise ValueError("Cartesia base URL must use secure WebSockets")
        if self.timeout <= 0:
            raise ValueError("Cartesia timeout must be positive")
