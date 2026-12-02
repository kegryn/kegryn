"""Privacy enforcement for user content entering agent conversations."""

from __future__ import annotations

import asyncio
from threading import Lock
from typing import Protocol

from ..frames.text import TextFrame


class TranscriptAnalyzer(Protocol):
    """Analyzes text and returns detected sensitive entity annotations."""

    def analyze(self, text: str) -> list[object]:
        """Return detected entities for a transcript."""


class TranscriptAnonymizer(Protocol):
    """Anonymizes text using analyzer results."""

    def anonymize(self, text: str, results: list[object]) -> str:
        """Return a sanitized transcript."""


class PrivacyProcessingError(RuntimeError):
    """Raised when content cannot be safely sanitized."""


class TranscriptPrivacy:
    """Sanitize final user transcripts before agent/provider processing."""

    def __init__(
        self,
        analyzer: TranscriptAnalyzer,
        anonymizer: TranscriptAnonymizer,
    ) -> None:
        self._analyzer = analyzer
        self._anonymizer = anonymizer
        self._lock = Lock()

    async def sanitize(self, frame: TextFrame) -> TextFrame:
        """Return a sanitized user transcript or fail closed."""
        if frame.role != "user" or not frame.is_final or not frame.text:
            return frame
        try:
            sanitized = await asyncio.to_thread(self._anonymize, frame.text)
        except Exception:
            raise PrivacyProcessingError(
                "transcript privacy processing failed; the original transcript was withheld"
            ) from None
        return TextFrame(
            session_id=frame.session_id,
            sequence=frame.sequence,
            text=sanitized,
            is_final=frame.is_final,
            role=frame.role,
        )

    def _anonymize(self, text: str) -> str:
        with self._lock:
            detections = self._analyzer.analyze(text)
            return self._anonymizer.anonymize(text, detections)
