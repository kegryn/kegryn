"""Reliability policies under failure, delayed media and worker shutdown."""

import asyncio
from collections.abc import AsyncIterator
from unittest.mock import AsyncMock, Mock

import pytest
from opentelemetry import context, trace
from runtime.bridge.service import Admission, RuntimeService
from runtime.execution.deadlines import bounded_stream
from runtime.frames.base import Frame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.pipeline.processor import Processor
from runtime.sessions.session import RuntimeSession
from runtime.telemetry.rpc import control_call, propagator


def test_first_event_retry_and_midstream_timeout() -> None:
    async def scenario() -> None:
        attempts = 0
        closed = 0

        async def provider() -> AsyncIterator[int]:
            nonlocal attempts, closed
            attempts += 1
            try:
                if attempts > 1:
                    yield 42
                await asyncio.Future[None]()
            finally:
                closed += 1

        stream = bounded_stream(provider, retry_first=True, seconds=0.01)
        assert await anext(stream) == 42
        with pytest.raises(TimeoutError):
            await anext(stream)
        assert attempts == closed == 2
        attempts = 0
        with pytest.raises(TimeoutError):
            await anext(bounded_stream(provider, seconds=0.01))
        assert attempts == 1

    asyncio.run(scenario())


def test_drain_preserves_active_calls_until_release() -> None:
    async def scenario() -> None:
        runtime = Mock(started=True, close_session=AsyncMock())
        service = RuntimeService(runtime, Mock())
        service._health = AsyncMock()
        leg = AsyncMock()
        admission = Admission(1, b"", 1234, leg)
        service._sessions["call"] = admission
        service._idle.clear()
        assert not (await service.GetRuntimeStatus(None, None)).draining
        draining = asyncio.create_task(service.drain(2))
        await asyncio.sleep(0)
        assert (await service.GetRuntimeStatus(None, None)).draining
        assert not draining.done()
        leg.close.assert_not_awaited()
        await service._stop("call", admission)
        await asyncio.wait_for(draining, 1)
        runtime.close_session.assert_awaited_once_with("call")
        assert (await service.GetRuntimeStatus(None, None)).draining

    asyncio.run(scenario())


def test_media_task_resumes_admission_trace_for_control_rpc() -> None:
    async def scenario() -> None:
        trace_id = "1234567890abcdef1234567890abcdef"
        parent = propagator.extract({"traceparent": f"00-{trace_id}-1234567890abcdef-01"})
        rpc = AsyncMock()

        class Callback(Processor):
            async def process(self, frame: Frame, ctx: PipelineContext) -> tuple[Frame, ...]:
                await control_call("Authorize", rpc, None, 1)
                return ()

        token = context.attach(parent)
        try:
            session = RuntimeSession("call", "agent", Pipeline((Callback(),)))
        finally:
            context.detach(token)
        before = trace.get_current_span()
        session.start()
        await session.process(Frame("call", 1))
        headers = dict(rpc.await_args.kwargs["metadata"])
        assert headers["traceparent"].split("-")[1] == trace_id
        assert trace.get_current_span() is before
        await session.close()

    asyncio.run(scenario())
