"""Deepgram streaming connection configuration."""

from dataclasses import dataclass, field
from urllib.parse import urlencode


@dataclass(frozen=True, slots=True)
class DeepgramConfig:
    """Credentials and defaults for Deepgram streaming endpoints."""

    api_key: str = field(repr=False)
    base_url: str = "wss://api.deepgram.com"
    model: str = "nova-3"
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip():
            raise ValueError("Deepgram API key must not be empty")
        if not self.base_url.startswith("wss://"):
            raise ValueError("Deepgram base URL must use secure WebSockets")
        if self.timeout <= 0:
            raise ValueError("Deepgram timeout must be positive")

    def transcription_url(
        self,
        *,
        sample_rate: int,
        channels: int,
        encoding: str = "linear16",
    ) -> str:
        """Build the Live transcription WebSocket URL."""
        if sample_rate <= 0 or channels <= 0:
            raise ValueError("sample_rate and channels must be positive")
        query = urlencode(
            {
                "model": self.model,
                "encoding": encoding,
                "sample_rate": sample_rate,
                "channels": channels,
                "interim_results": "true",
                "punctuate": "true",
                "smart_format": "true",
                # Request a pause hint before the local 320 ms silence floor.
                "endpointing": "200",
            }
        )
        return f"{self.base_url.rstrip('/')}/v1/listen?{query}"
