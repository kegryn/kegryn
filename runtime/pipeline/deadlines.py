"""Deadlines cover provider waits only, excluding downstream backpressure."""

import asyncio
from collections.abc import AsyncGenerator, AsyncIterator, Callable


async def bounded_stream[T](
    open_stream: Callable[[], AsyncIterator[T]], *, retry_first: bool = False, seconds: float = 15
) -> AsyncGenerator[T]:
    """Retry one first-event timeout only for explicitly replayable requests."""
    for attempt in range(2):
        stream = open_stream()
        received = False
        try:
            while True:
                deadline = asyncio.timeout(seconds)
                try:
                    async with deadline:
                        item = await anext(stream)
                except StopAsyncIteration:
                    return
                except TimeoutError:
                    if not deadline.expired() or received or attempt or not retry_first:
                        raise
                    break
                received = True
                yield item
        finally:
            if hasattr(stream, "aclose"):
                await stream.aclose()
        await asyncio.sleep(0.1)
