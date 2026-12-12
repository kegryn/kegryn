"""PII anonymization for final user transcript frames."""

from __future__ import annotations

import asyncio
from collections.abc import Sequence
from threading import Lock

from ..pipeline.contracts import Frame, PipelineContext, TextFrame, TextProcessor
from .analyzer import PresidioAnalyzer
from .anonymizer import PresidioAnonymizer


class PrivacyProcessingError(RuntimeError):
    """Raised when a transcript cannot be safely anonymized."""


class PIIAnonymizationProcessor(TextProcessor):
    """Anonymize final user transcripts before they reach downstream stages."""

    def __init__(
        self,
        analyzer: PresidioAnalyzer,
        anonymizer: PresidioAnonymizer,
    ) -> None:
        self._analyzer = analyzer
        self._anonymizer = anonymizer
        self._lock = Lock()

    async def process_text(
        self,
        frame: TextFrame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        if frame.role != "user" or not frame.is_final:
            return (frame,)
        if not frame.text:
            return (frame,)

        try:
            sanitized = await asyncio.to_thread(self._anonymize, frame.text)
        except Exception:
            raise PrivacyProcessingError(
                "transcript privacy processing failed; the original transcript was withheld"
            ) from None

        return (
            TextFrame(
                session_id=frame.session_id,
                sequence=frame.sequence,
                text=sanitized,
                is_final=frame.is_final,
                role=frame.role,
            ),
        )

    def _anonymize(self, text: str) -> str:
        with self._lock:
            detections = self._analyzer.analyze(text)
            return self._anonymizer.anonymize(text, detections)
