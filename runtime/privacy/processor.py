"""Fail-closed privacy checks for speech and tool payloads."""

from __future__ import annotations

import asyncio
import re
from collections.abc import Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
from time import monotonic
from typing import cast

from ..pipeline.contracts import (
    Frame,
    PipelineContext,
    TextFrame,
    TextProcessor,
    ToolCallFrame,
    ToolResultFrame,
)
from .analyzer import PresidioAnalyzer
from .anonymizer import PresidioAnonymizer

_SECRET_FIELD = re.compile(
    r"(?:password|passwd|passphrase|passcode|secret|apikey|token|authorization|cookie|"
    r"privatekey|credential|pin|otp|cvv|cvc|verificationcode|securitycode|sessionid|pwd)$"
)
_PERSONAL_FIELD = re.compile(
    r"(?:ssn|socialsecuritynumber|passportnumber|cardnumber|accountnumber|routingnumber|"
    r"dateofbirth|dob|iban|phone|phonenumber|streetaddress|email|emailaddress|fullname|firstname|lastname)$"
)


class PrivacyProcessingError(RuntimeError):
    """Raised when a transcript cannot be safely anonymized."""


class PIIAnonymizationProcessor(TextProcessor):
    """Run one complete privacy boundary on an exclusive analyzer pair."""

    MAX_TEXT = 32768

    def __init__(
        self,
        analyzer: PresidioAnalyzer,
        anonymizer: PresidioAnonymizer,
        *additional: tuple[PresidioAnalyzer, PresidioAnonymizer],
        timeout_ms: int = 500,
    ) -> None:
        if not 1 <= timeout_ms <= 10000:
            raise ValueError("privacy timeout must be between 1 and 10000 ms")
        self._timeout = timeout_ms / 1000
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

    async def sanitize(self, text: str) -> str:
        return cast(str, await self._checked(text))

    async def payload(self, value: Mapping[str, object]) -> Mapping[str, object]:
        return cast(Mapping[str, object], await self._checked(value))

    async def _checked(self, value: object) -> object:
        try:
            async with asyncio.timeout(self._timeout):
                return await self._sanitize(value, monotonic() + self._timeout)
        except Exception:
            raise PrivacyProcessingError("privacy check failed, content withheld") from None

    async def _sanitize(self, value: object, deadline: float) -> object:
        # Acquire before submitting so the executor cannot accumulate transcripts.
        pair = await self._available.get()
        self._available.task_done()
        analyzer, anonymizer = pair

        remaining = self.MAX_TEXT
        nodes = 512

        def redact(text: str) -> str:
            nonlocal remaining
            if monotonic() >= deadline:
                raise TimeoutError
            remaining -= len(text)
            if remaining < 0:
                raise PrivacyProcessingError("privacy text limit exceeded")
            return anonymizer.anonymize(text, analyzer.analyze(text))

        def visit(item: object, depth: int = 0) -> object:
            nonlocal nodes
            nodes -= 1
            if depth > 16 or nodes < 0:
                raise PrivacyProcessingError("privacy structure limit exceeded")
            if isinstance(item, Mapping):
                clean: dict[str, object] = {}
                for key, child in item.items():
                    if not isinstance(key, str) or len(key) > 128 or len(clean) >= 128:
                        raise PrivacyProcessingError("invalid tool field")
                    if redact(key) != key:
                        raise PrivacyProcessingError("sensitive tool field")
                    field = re.sub("[^a-z0-9]", "", key.lower())
                    if _SECRET_FIELD.search(field):
                        clean[key] = "<CREDENTIAL>"
                    elif _PERSONAL_FIELD.search(field):
                        clean[key] = "<PII>"
                    else:
                        clean[key] = visit(child, depth + 1)
                return clean
            if isinstance(item, (list, tuple)):
                return [visit(child, depth + 1) for child in item]
            if isinstance(item, str):
                return redact(item)
            if isinstance(item, (int, float)) and not isinstance(item, bool):
                text = str(item)
                sanitized = redact(text)
                return item if text == sanitized else sanitized
            if item is None or isinstance(item, bool):
                return item
            raise PrivacyProcessingError("invalid tool value")

        try:
            job = asyncio.get_running_loop().run_in_executor(self._executor, visit, value)
        except BaseException:
            self._available.put_nowait(pair)
            raise

        def release(done: asyncio.Future[object]) -> None:
            # Cancellation of a caller cannot stop native NLP already running.
            self._available.put_nowait(pair)
            if not done.cancelled():
                done.exception()

        job.add_done_callback(release)
        return await asyncio.shield(job)

    async def process(self, frame: Frame, context: PipelineContext) -> Sequence[Frame]:
        if isinstance(frame, ToolCallFrame):
            return (replace(frame, arguments=await self.payload(frame.arguments)),)
        if isinstance(frame, ToolResultFrame):
            return (replace(frame, result=await self.payload(frame.result)),)
        return await super().process(frame, context)

    async def process_text(self, frame: TextFrame, context: PipelineContext) -> Sequence[Frame]:
        if not frame.is_final:
            return ()
        return (replace(frame, text=await self.sanitize(frame.text)),)
