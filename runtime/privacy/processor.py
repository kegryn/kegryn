"""Fail-closed privacy checks for speech and tool payloads."""

from __future__ import annotations

import asyncio
import re
from abc import abstractmethod
from collections import OrderedDict
from collections.abc import Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
from functools import partial
from time import monotonic
from typing import cast

from ..frames.base import Frame
from ..frames.text import TextFrame
from ..frames.tools import ToolCallFrame, ToolReadBatch, ToolResultFrame
from ..pipeline.context import PipelineContext
from ..pipeline.processor import Processor
from ..telemetry.metrics import MetricRegistry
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


class PrivacyProcessor(Processor):
    MAX_TEXT = 32768

    @abstractmethod
    async def _checked(self, value: object) -> object: ...

    async def sanitize(self, text: str) -> str:
        return cast(str, await self._checked(text))

    async def payload(self, value: Mapping[str, object]) -> Mapping[str, object]:
        return cast(Mapping[str, object], await self._checked(value))

    async def process(self, frame: Frame, context: PipelineContext) -> Sequence[Frame]:
        if isinstance(frame, ToolReadBatch):
            # Apply one deadline and one payload budget to the entire batch.
            arguments = cast(
                list[Mapping[str, object]],
                await self._checked([call.arguments for call in frame.calls]),
            )
            calls = tuple(
                replace(call, arguments=clean)
                for call, clean in zip(frame.calls, arguments, strict=True)
            )
            return (replace(frame, calls=calls),)
        if isinstance(frame, ToolCallFrame):
            return (replace(frame, arguments=await self.payload(frame.arguments)),)
        if isinstance(frame, ToolResultFrame):
            return (replace(frame, result=await self.payload(frame.result)),)
        if not isinstance(frame, TextFrame):
            return (frame,)
        if not frame.is_final:
            return ()
        return (replace(frame, text=await self.sanitize(frame.text)),)


class PIIAnonymizationProcessor(PrivacyProcessor):
    """Run one complete privacy boundary on an exclusive analyzer pair."""

    def __init__(
        self,
        analyzer: PresidioAnalyzer,
        anonymizer: PresidioAnonymizer,
        *additional: tuple[PresidioAnalyzer, PresidioAnonymizer],
        timeout_ms: int = 500,
        batch_size: int = 8,
        metrics: MetricRegistry | None = None,
    ) -> None:
        if not 1 <= timeout_ms <= 10000:
            raise ValueError("privacy timeout must be between 1 and 10000 ms")
        if not 1 <= batch_size <= 32:
            raise ValueError("privacy batch size must be between 1 and 32")
        self._batch_size = batch_size
        self._timeouts = (metrics or MetricRegistry()).counter("runtime_privacy_timeouts_total")
        self._pending: OrderedDict[asyncio.Future[str], str] = OrderedDict()
        self._scheduled: asyncio.Handle | None = None
        self._closed = False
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
        self._closed = True
        if self._scheduled:
            self._scheduled.cancel()
        while self._pending:
            future, _ = self._pending.popitem(last=False)
            if not future.done():
                future.set_exception(PrivacyProcessingError("privacy processor closed"))
        await asyncio.to_thread(self._executor.shutdown, wait=True, cancel_futures=True)

    def _schedule(self) -> None:
        if self._pending and not self._available.empty() and self._scheduled is None:
            self._scheduled = asyncio.get_running_loop().call_soon(self._dispatch)

    def _dispatch(self) -> None:
        self._scheduled = None
        while self._pending and not self._available.empty():
            batch = []
            while self._pending and len(batch) < self._batch_size:
                future, text = self._pending.popitem(last=False)
                if not future.done():
                    batch.append((text, future))
            if not batch:
                break
            pair = self._available.get_nowait()
            self._available.task_done()
            try:
                job = asyncio.get_running_loop().run_in_executor(
                    self._executor, self._redact_batch, *pair, [text for text, _ in batch]
                )
            except Exception:
                self._available.put_nowait(pair)
                for _, future in batch:
                    future.set_exception(PrivacyProcessingError("privacy unavailable"))
                continue
            job.add_done_callback(partial(self._complete, pair, [f for _, f in batch]))

    @staticmethod
    def _redact_batch(
        analyzer: PresidioAnalyzer, anonymizer: PresidioAnonymizer, texts: list[str]
    ) -> list[str]:
        results = analyzer.analyze_batch(texts) if len(texts) > 1 else [analyzer.analyze(texts[0])]
        return [
            anonymizer.anonymize(text, spans) for text, spans in zip(texts, results, strict=True)
        ]

    def _complete(
        self,
        pair: tuple[PresidioAnalyzer, PresidioAnonymizer],
        futures: list[asyncio.Future[str]],
        job: asyncio.Future[list[str]],
    ) -> None:
        self._available.put_nowait(pair)
        self._schedule()
        try:
            results = job.result()
        except (Exception, asyncio.CancelledError):
            for future in futures:
                if not future.done():
                    future.set_exception(PrivacyProcessingError("privacy batch failed"))
            return
        for future, result in zip(futures, results, strict=True):
            if not future.done():
                future.set_result(result)

    async def _checked(self, value: object) -> object:
        return await self.check(value, credentials_only=False)

    async def check(self, value: object, *, credentials_only: bool) -> object:
        try:
            if self._closed:
                raise PrivacyProcessingError("privacy processor closed")
            async with asyncio.timeout(self._timeout):
                if not credentials_only and isinstance(value, str) and 0 < len(value) <= 1024:
                    if len(self._pending) >= 512:
                        raise PrivacyProcessingError("privacy queue full")
                    future: asyncio.Future[str] = asyncio.get_running_loop().create_future()
                    self._pending[future] = value
                    self._schedule()
                    try:
                        return await future
                    finally:
                        # Drop expired transcripts even if all engines are blocked.
                        self._pending.pop(future, None)
                return await self._sanitize(value, monotonic() + self._timeout, credentials_only)
        except TimeoutError:
            self._timeouts.increment()
            raise PrivacyProcessingError("privacy deadline exceeded, content withheld") from None
        except Exception:
            raise PrivacyProcessingError("privacy check failed, content withheld") from None

    async def _sanitize(self, value: object, deadline: float, credentials_only: bool) -> object:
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
            spans = analyzer.credentials(text) if credentials_only else analyzer.analyze(text)
            return anonymizer.anonymize(text, spans)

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
                    elif not credentials_only and _PERSONAL_FIELD.search(field):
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
            self._schedule()
            if not done.cancelled():
                done.exception()

        job.add_done_callback(release)
        return await asyncio.shield(job)


class CredentialProcessor(PrivacyProcessor):
    """Use the same bounded executor without changing other sessions' privacy policy."""

    def __init__(self, engine: PIIAnonymizationProcessor) -> None:
        self._engine = engine

    async def _checked(self, value: object) -> object:
        return await self._engine.check(value, credentials_only=True)
