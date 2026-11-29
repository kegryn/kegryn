"""Presidio-backed replacement of detected sensitive transcript entities."""

from collections.abc import Sequence

from presidio_analyzer import RecognizerResult
from presidio_anonymizer import AnonymizerEngine
from presidio_anonymizer.entities import OperatorConfig


class PresidioAnonymizer:
    """Replace each detected entity with a typed, non-reversible placeholder."""

    def __init__(self) -> None:
        self._engine = AnonymizerEngine()

    def anonymize(
        self,
        text: str,
        results: Sequence[RecognizerResult],
    ) -> str:
        """Return text with recognized entities replaced by typed placeholders."""
        if not results:
            return text

        operators = {
            result.entity_type: OperatorConfig(
                "replace",
                {"new_value": f"<{result.entity_type}>"},
            )
            for result in results
        }
        operators["DEFAULT"] = OperatorConfig(
            "replace",
            {"new_value": "<PII>"},
        )
        return self._engine.anonymize(
            text=text,
            analyzer_results=list(results),
            operators=operators,
        ).text
