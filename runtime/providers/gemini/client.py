"""Google Gemini API client configuration."""

from dataclasses import dataclass, field


@dataclass(frozen=True, slots=True)
class GeminiConfig:
    """Credentials and defaults for Gemini streaming generation."""

    api_key: str = field(repr=False)
    base_url: str = "https://generativelanguage.googleapis.com"
    model: str = "gemini-2.5-flash"
    timeout: float = 60.0

    def __post_init__(self) -> None:
        if not self.api_key.strip() or not self.model.strip():
            raise ValueError("Gemini API key and model must not be empty")
        if not self.base_url.startswith("https://"):
            raise ValueError("Gemini base URL must use HTTPS")
        if self.timeout <= 0:
            raise ValueError("Gemini timeout must be positive")
