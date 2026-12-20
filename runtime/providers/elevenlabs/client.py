"""ElevenLabs WebSocket text-to-speech configuration."""

from dataclasses import dataclass, field


@dataclass(frozen=True, slots=True)
class ElevenLabsConfig:
    """Credentials and defaults for ElevenLabs streaming synthesis."""

    api_key: str = field(repr=False)
    base_url: str = "wss://api.elevenlabs.io"
    model_id: str = "eleven_flash_v2_5"
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip() or not self.model_id.strip():
            raise ValueError("ElevenLabs API key and model ID must not be empty")
        if not self.base_url.startswith("wss://"):
            raise ValueError("ElevenLabs base URL must use secure WebSockets")
        if self.timeout <= 0:
            raise ValueError("ElevenLabs timeout must be positive")
