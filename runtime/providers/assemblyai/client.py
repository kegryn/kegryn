"""AssemblyAI streaming WebSocket configuration."""

from dataclasses import dataclass, field
from urllib.parse import urlencode


@dataclass(frozen=True, slots=True)
class AssemblyAIConfig:
    """Credentials and defaults for AssemblyAI real-time transcription."""

    api_key: str = field(repr=False)
    base_url: str = "wss://streaming.assemblyai.com"
    speech_model: str = "assemblyai-stt-3-7-realtime-agent"
    timeout: float = 30.0

    def __post_init__(self) -> None:
        if not self.api_key.strip() or not self.speech_model.strip():
            raise ValueError("AssemblyAI API key must not be empty")
        if not self.base_url.startswith("wss://"):
            raise ValueError("AssemblyAI base URL must use secure WebSockets")
        if self.timeout <= 0:
            raise ValueError("AssemblyAI timeout must be positive")

    def transcription_url(self, sample_rate: int) -> str:
        """Build the AssemblyAI streaming transcription URL."""
        if sample_rate <= 0:
            raise ValueError("sample_rate must be positive")
        query = urlencode(
            {
                "sample_rate": sample_rate,
                "speech_model": self.speech_model,
                "format_turns": "true",
            }
        )
        return f"{self.base_url.rstrip('/')}/v3/ws?{query}"
