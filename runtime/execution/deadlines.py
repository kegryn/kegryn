"""Bound provider waits without charging downstream backpressure."""

import asyncio
from collections.abc import AsyncGenerator, AsyncIterator, Callable, Iterator
from contextlib import contextmanager
from time import monotonic

from ..providers.common import ProviderDisconnected, ProviderError, RateLimited


class CircuitOpen(ProviderError):
    """The provider is cooling down or already has a recovery probe."""


class Circuit:
    """Worker-local breaker. Only the first request after cooldown may probe."""

    def __init__(self) -> None:
        self.failures = 0
        self.until = 0.0
        self.probing = False

    def failed(self, error: BaseException) -> None:
        self.failures += 1
        if self.probing or self.failures >= 3 or isinstance(error, RateLimited):
            self.until = monotonic() + 15

    @contextmanager
    def attempt(self) -> Iterator[None]:
        if self.probing or monotonic() < self.until:
            raise CircuitOpen("provider circuit open")
        probe = self.probing = bool(self.until)
        try:
            yield
        except (ProviderDisconnected, OSError) as exc:
            self.failed(exc)
            raise
        else:
            if probe or not self.until:
                self.failures = 0
                self.until = 0.0
        finally:
            if probe:
                self.probing = False


async def bounded_stream[T](
    open_stream: Callable[[], AsyncIterator[T]],
    *,
    retry_first: bool = False,
    seconds: float = 15,
    circuit: Circuit | None = None,
    observe_wait: Callable[[float], None] | None = None,
) -> AsyncGenerator[T]:
    """Retry once before output, only for replayable transient failures."""
    breaker = circuit or Circuit()
    for attempt in range(2):
        received = False
        try:
            with breaker.attempt():
                stream = open_stream()
                waited = 0.0
                try:
                    while True:
                        try:
                            started = monotonic()
                            async with asyncio.timeout(seconds):
                                item = await anext(stream)
                        except StopAsyncIteration:
                            return
                        finally:
                            waited += monotonic() - started
                        received = True
                        try:
                            yield item
                        except GeneratorExit:
                            if getattr(item, "is_final", False):
                                return
                            raise
                finally:
                    if observe_wait:
                        observe_wait(waited)
                    if hasattr(stream, "aclose"):
                        await stream.aclose()
        except (ProviderDisconnected, OSError) as error:
            if received or attempt or not retry_first or isinstance(error, RateLimited):
                raise
            await asyncio.sleep(0.1)
