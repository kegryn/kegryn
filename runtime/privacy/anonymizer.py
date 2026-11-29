"""Presidio-backed anonymization of detected sensitive transcript entities."""

from collections.abc import Sequence

from presidio_analyzer import RecognizerResult
from presidio_anonymizer import AnonymizerEngine
from presidio_anonymizer.entities import OperatorConfig

from .config import PrivacyConfig


class PresidioAnonymizer:
    """Apply the configured Presidio operator to detected transcript entities."""

    def __init__(self, config: PrivacyConfig) -> None:
        self._config = config
        self._engine = AnonymizerEngine()

    def anonymize(
        self,
        text: str,
        results: Sequence[RecognizerResult],
    ) -> str:
        """Return text with detected entities anonymized."""
        if not results:
            return text

        operator = self._config.anonymizer_operator
        if operator == "replace":
            operators = {
                result.entity_type: OperatorConfig(
                    operator,
                    {
                        "new_value": self._config.redaction_text.replace(
                            "{entity_type}",
                            result.entity_type,
                        )
                    },
                )
                for result in results
            }
            operators["DEFAULT"] = OperatorConfig(
                operator,
                {
                    "new_value": self._config.redaction_text.replace(
                        "{entity_type}",
                        "PII",
                    )
                },
            )
        else:
            operators = {
                result.entity_type: OperatorConfig(operator)
                for result in results
            }
            operators["DEFAULT"] = OperatorConfig(operator)

        return self._engine.anonymize(
            text=text,
            analyzer_results=list(results),
            operators=operators,
        ).text
