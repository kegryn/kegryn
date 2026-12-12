"""Race and cleanup tests for runtime lifecycle coordination."""

import asyncio

import pytest
from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.frames.base import Frame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.runtime import Runtime


class BlockingProcessor(Processor):
    """Processor that exposes cancellation and cleanup ordering."""

    def __init__(self) -> None:
        self.started = asyncio.Event()
        self.cancelled = asyncio.Event()
        self.closed_sessions: list[str] = []
        self.closed = False

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        self.started.set()
        try:
            await asyncio.Event().wait()
        except asyncio.CancelledError:
            self.cancelled.set()
            raise
        return (frame,)

    async def on_session_end(self, session_id: str) -> None:
        self.closed_sessions.append(session_id)

    async def close(self) -> None:
        self.closed = True


def test_runtime_shutdown_cancels_inflight_process_and_is_idempotent() -> None:
    async def scenario() -> None:
        processor = BlockingProcessor()
        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="agent-1", name="Assistant"))
        await runtime.register_agent(agent, Pipeline((processor,)))
        await runtime.start()
        await runtime.create_session("call-1", agent.agent_id)

        frame_task = asyncio.create_task(
            runtime.process(
                "call-1",
                TextFrame(
                    session_id="call-1",
                    sequence=0,
                    text="hello",
                    is_final=True,
                    role="user",
                ),
            )
        )
        await processor.started.wait()

        await asyncio.wait_for(
            asyncio.gather(runtime.close(), runtime.close()),
            timeout=2.0,
        )
        frame_result = await asyncio.gather(frame_task, return_exceptions=True)

        assert isinstance(frame_result[0], asyncio.CancelledError)
        assert processor.cancelled.is_set()
        assert processor.closed_sessions == ["call-1"]
        assert processor.closed
        assert runtime.metrics.gauge("runtime_sessions_active").value == 0
        assert not runtime.started

        with pytest.raises(RuntimeError, match="not accepting"):
            await runtime.process(
                "call-1",
                TextFrame(
                    session_id="call-1",
                    sequence=1,
                    text="late frame",
                    is_final=True,
                    role="user",
                ),
            )

    asyncio.run(scenario())


def test_runtime_shutdown_rejects_new_sessions_and_processes() -> None:
    async def scenario() -> None:
        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="agent-2", name="Assistant"))
        await runtime.register_agent(agent, Pipeline(()))
        await runtime.start()
        await runtime.create_session("call-2", agent.agent_id)

        closing = asyncio.create_task(runtime.close())
        await asyncio.sleep(0)
        with pytest.raises(RuntimeError, match="not accepting"):
            await runtime.create_session("call-3", agent.agent_id)
        with pytest.raises(RuntimeError, match="not accepting"):
            await runtime.process(
                "call-2",
                TextFrame(
                    session_id="call-2",
                    sequence=0,
                    text="late frame",
                    is_final=True,
                    role="user",
                ),
            )
        await closing

    asyncio.run(scenario())


def test_runtime_close_cleans_every_session_when_one_cleanup_fails() -> None:
    async def scenario() -> None:
        class FailingCleanup(Processor):
            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                return (frame,)

            async def on_session_end(self, session_id: str) -> None:
                if session_id == "call-fail":
                    raise RuntimeError("session cleanup failed")

        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="agent-3", name="Assistant"))
        await runtime.register_agent(agent, Pipeline((FailingCleanup(),)))
        await runtime.start()
        await runtime.create_session("call-fail", agent.agent_id)
        await runtime.create_session("call-ok", agent.agent_id)

        with pytest.raises(BaseExceptionGroup, match="shutdown encountered failures"):
            await runtime.close()

        assert runtime.metrics.gauge("runtime_sessions_active").value == 0
        assert agent.state.value == "stopped"

    asyncio.run(scenario())


def test_runtime_session_close_racing_runtime_shutdown_keeps_gauge_zero() -> None:
    async def scenario() -> None:
        cleanup_started = asyncio.Event()
        release_cleanup = asyncio.Event()

        class SlowCleanup(Processor):
            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                return (frame,)

            async def on_session_end(self, session_id: str) -> None:
                cleanup_started.set()
                await release_cleanup.wait()

        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="agent-4", name="Assistant"))
        await runtime.register_agent(agent, Pipeline((SlowCleanup(),)))
        await runtime.start()
        await runtime.create_session("call-4", agent.agent_id)

        closing_session = asyncio.create_task(runtime.close_session("call-4"))
        await cleanup_started.wait()
        closing_runtime = asyncio.create_task(runtime.close())
        await asyncio.sleep(0)
        release_cleanup.set()
        await asyncio.gather(closing_session, closing_runtime)

        assert runtime.metrics.gauge("runtime_sessions_active").value == 0

    asyncio.run(scenario())


def test_cancelled_close_caller_cannot_release_session_id_early() -> None:
    async def scenario() -> None:
        entered = asyncio.Event()
        release = asyncio.Event()
        ended: list[str] = []

        class Cleanup(Processor):
            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                return (frame,)

            async def on_session_end(self, session_id: str) -> None:
                ended.append(session_id)
                entered.set()
                await release.wait()

        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="a", name="Assistant"))
        await runtime.register_agent(agent, Pipeline((Cleanup(),)))
        async with runtime:
            original = await runtime.create_session("call", "a")
            closing = asyncio.create_task(runtime.close_session("call"))
            await asyncio.wait_for(entered.wait(), 1)
            closing.cancel()
            with pytest.raises(asyncio.CancelledError):
                await closing
            try:
                with pytest.raises(ValueError, match="already active"):
                    await runtime.create_session("call", "a")
                waiter = asyncio.create_task(runtime.close_session("call"))
                await asyncio.sleep(0)
                assert not waiter.done()
            finally:
                release.set()
            await asyncio.wait_for(waiter, 1)
            assert ended == ["call"]
            assert original.state.value == "closed"
            assert await runtime.create_session("call", "a") is not original
        assert ended == ["call", "call"]

    asyncio.run(scenario())
