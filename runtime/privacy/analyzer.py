"""Presidio-backed detection of sensitive transcript entities."""

from presidio_analyzer import AnalyzerEngine, RecognizerResult
from presidio_analyzer.nlp_engine import NlpEngineProvider

from .config import PrivacyConfig


class PresidioAnalyzer:
    """Analyze text using a configured spaCy model and Presidio recognizers."""

    def __init__(self, config: PrivacyConfig) -> None:
        self._config = config
        provider = NlpEngineProvider(
            nlp_configuration={
                "nlp_engine_name": "spacy",
                "models": [
                    {
                        "lang_code": config.language,
                        "model_name": config.spacy_model,
                    }
                ],
            }
        )
        nlp_engine = provider.create_engine()
        self._engine = AnalyzerEngine(
            nlp_engine=nlp_engine,
            supported_languages=[config.language],
        )

    def analyze(self, text: str) -> list[RecognizerResult]:
        """Return configured PII detections for one transcript."""
        if not text:
            return []
        return self._engine.analyze(
            text=text,
            language=self._config.language,
            entities=list(self._config.entities),
            score_threshold=self._config.score_threshold,
        )
