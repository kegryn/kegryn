"""PII anonymization for final user transcript frames."""

from __future__ import annotations

import asyncio
from collections.abc import Sequence
from concurrent.futures import ThreadPoolExecutor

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
        *additional: tuple[PresidioAnalyzer, PresidioAnonymizer],
    ) -> None:
        pairs = ((analyzer, anonymizer), *additional)
        self._available: asyncio.Queue[tuple[PresidioAnalyzer, PresidioAnonymizer]] = asyncio.Queue(
            len(pairs)
        )
        for pair in pairs:
            self._available.put_nowait(pair)
        self._executor = ThreadPoolExecutor(max_workers=len(pairs), thread_name_prefix="presidio")

    async def shutdown(self) -> None:
        """The service owns this executor across all agent pipelines."""
        await asyncio.to_thread(self._executor.shutdown, wait=True, cancel_futures=True)

    async def _sanitize(self, text: str) -> str:
        # Acquire before submitting so the executor cannot accumulate transcripts.
        pair = await self._available.get()
        self._available.task_done()
        analyzer, anonymizer = pair

        def run() -> str:
            return anonymizer.anonymize(text, analyzer.analyze(text))

        try:
            job = asyncio.get_running_loop().run_in_executor(self._executor, run)
        except BaseException:
            self._available.put_nowait(pair)
            raise

        def release(done: asyncio.Future[str]) -> None:
            # Cancellation of a caller cannot stop native NLP already running.
            self._available.put_nowait(pair)
            if not done.cancelled():
                done.exception()

        job.add_done_callback(release)
        return await asyncio.shield(job)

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
            sanitized = await self._sanitize(frame.text)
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
