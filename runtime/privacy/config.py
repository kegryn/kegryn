"""Configuration for transcript PII detection and anonymization."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class PrivacyConfig:
    """Presidio language, model, and entity selection."""

    language: str = "en"
    spacy_model: str = "en_core_web_sm"
    score_threshold: float = 0.5
    entities: tuple[str, ...] = (
        "CREDIT_CARD",
        "EMAIL_ADDRESS",
        "IBAN_CODE",
        "PERSON",
        "PHONE_NUMBER",
        "US_BANK_NUMBER",
    )

    def __post_init__(self) -> None:
        if not self.language.strip():
            raise ValueError("language must not be empty")
        if not self.spacy_model.strip():
            raise ValueError("spacy_model must not be empty")
        if not 0.0 <= self.score_threshold <= 1.0:
            raise ValueError("score_threshold must be between 0 and 1")
        if not self.entities:
            raise ValueError("at least one PII entity must be configured")
        if any(not entity.strip() for entity in self.entities):
            raise ValueError("PII entity names must not be empty")
