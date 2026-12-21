"""Presidio-backed detection of sensitive transcript entities."""

from presidio_analyzer import AnalyzerEngine, Pattern, PatternRecognizer, RecognizerResult
from presidio_analyzer.nlp_engine import NlpArtifacts, NlpEngineProvider

from .config import PrivacyConfig

# Keep offsets in the original transcript, including punctuation inserted by STT.
_DIGIT = r"(?:zero|oh|one|two|three|four|five|six|seven|eight|nine|\d)"
_SEPARATOR = r"[\s,./()-]*"
_PATTERNS = {
    "EMAIL_ADDRESS": (
        r"[\w.!#$%&'*+/=?^_`{|}~-]+@[\w-]+(?:\.[\w-]+)+",
        r"\b[\w.+-]+(?:\s+(?:dot|dash|underscore|plus)\s+[\w-]+)*"
        r"(?:\s+at\s+|\s*@\s*)[\w-]+(?:(?:\s+dot\s+|\.)[\w-]+)+\b",
    ),
    "SPOKEN_NUMBER": (
        rf"(?<!\w)(?:(?:double|triple)\s+)?{_DIGIT}"
        rf"(?:{_SEPARATOR}(?:(?:double|triple)\s+)?{_DIGIT}){{5,}}(?!\w)",
        r"\b(?:social security|ssn|account number|routing number|card number|"
        r"date of birth|passport number|phone number|mobile number)\b[\s:=]+[^\r\n]+",
    ),
    "LOCATION": (r"\b(?:home|billing|shipping|postal|street) address\b[\s:=]+[^\r\n]+",),
    "CREDENTIAL": (
        r"\b(?:password|passphrase|passcode|pin|otp|cvv|cvc|security code|"
        r"verification code|one[ -]time (?:password|code|pin)|api[ _-]?(?:key|secret)|"
        r"(?:access|refresh|auth|session)[ _-]?token|client[ _-]?secret|authorization)"
        r"""["']?\s*(?:[:=]|\bis\b|\bwas\b|\s)\s*[^\r\n]+""",
        r"\b(?:token|secret|code|pwd|passwd|cookie|session[ _-]?id)"
        r"""["']?\s*(?:[:=]|\bis\b)\s*[^\r\n]+""",
        r"\b(?:bearer|basic)\s+[a-z0-9._~+/=-]{6,}",
        r"\b(?:lm_org_|sk[-_]|pk_live_|gh[pousr]_|github_pat_|xox[baprs]-|AKIA|AIza)[\w-]{10,}",
        r"\beyJ[\w-]+\.[\w-]+\.[\w-]+",
        r"-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*",
    ),
}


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

        # The stock email validator fetches the public suffix list. Match
        # locally, including private domains, with no network dependency.
        self._engine.registry.remove_recognizer("EmailRecognizer")
        for entity, expressions in _PATTERNS.items():
            recognizer = PatternRecognizer(
                name=f"Kegryn{entity}",
                supported_language=config.language,
                supported_entity=entity,
                patterns=[
                    Pattern(f"{entity}_{i}", expr, 1.0) for i, expr in enumerate(expressions)
                ],
            )
            self._engine.registry.add_recognizer(recognizer)
            if entity == "CREDENTIAL":
                self._credentials = recognizer

    def credentials(self, text: str) -> list[RecognizerResult]:
        return self._credentials.analyze(text, entities=["CREDENTIAL"])

    def analyze(
        self, text: str, *, artifacts: NlpArtifacts | None = None
    ) -> list[RecognizerResult]:
        """Return configured PII detections for one transcript."""
        if not text:
            return []
        return self._engine.analyze(
            text=text,
            language=self._config.language,
            nlp_artifacts=artifacts,
            entities=list(self._config.entities),
            score_threshold=self._config.score_threshold,
        )

    def analyze_batch(self, texts: list[str]) -> list[list[RecognizerResult]]:
        """Batch only spaCy inference. Each document keeps its own offsets and context."""
        language = self._config.language
        documents = self._engine.nlp_engine.process_batch(texts, language, batch_size=len(texts))
        results = []
        for original, (text, artifacts) in zip(texts, documents, strict=True):
            if original != text:
                raise ValueError("unexpected NLP document order")
            results.append(self.analyze(text, artifacts=artifacts))
        return results
