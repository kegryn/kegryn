"""Tool scheduling through the session worker, pipeline and authorization boundary."""

import asyncio
from datetime import UTC, datetime, timedelta

import pytest
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.frames.tools import ToolCallFrame, ToolResultFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors import tools
from runtime.processors.llm import LLMGenerationProcessor
from runtime.providers.contracts import ToolAuthorization, ToolDefinition
from runtime.providers.events import TextDelta, ToolCallEvent
from runtime.sessions.session import RuntimeSession


class Gateway:
    def __init__(self):
        self.calls = []
        self.started = asyncio.Event()
        self.release = asyncio.Event()
        self.cancelled = asyncio.Event()

    async def authorize_tool(self, **kwargs):
        return ToolAuthorization("grant", datetime.now(UTC) + timedelta(seconds=10))

    async def execute(self, arguments, **kwargs):
        index = arguments["index"]
        self.calls.append(index)
        self.started.set()
        try:
            await self.release.wait()
        except asyncio.CancelledError:
            self.cancelled.set()
            raise
        return {"index": index}


class Model:
    def __init__(self, names, repeat=False):
        self.names = names
        self.repeat = repeat
        self.requests = []

    async def stream_generate(self, prompt, *, messages, **kwargs):
        self.requests.append(messages)
        if self.repeat or len(self.requests) == 1:
            for i, name in enumerate(self.names):
                yield ToolCallEvent(f"{len(self.requests)}-{i}", name, {"index": i})
        yield TextDelta("", True)


def session_for(model, gateway, rounds=5):
    session = RuntimeSession(
        "call",
        "agent",
        Pipeline(
            (
                LLMGenerationProcessor(model, max_tool_rounds=rounds),
                tools.ToolInvocationProcessor(gateway, gateway),
            )
        ),
    )
    session.context.metadata["agent_tools"] = tuple(
        ToolDefinition(name, name, name, {}) for name in ("read", "write")
    )
    session.start()
    return session


def test_parallel_reads_preserve_order_and_respect_write_barriers():
    class Ordered(Gateway):
        async def execute(self, arguments, **kwargs):
            i = arguments["index"]
            if i == 3:
                self.release.set()
            if i == 4:
                assert set(self.calls) == set(range(4))
            if i == 5:
                assert self.calls[-1] == 4
            await self.release.wait()
            if i == 0:
                await asyncio.sleep(0)
            return await super().execute(arguments=arguments)

    async def scenario():
        model = Model(["read"] * 4 + ["write", "read"])
        gateway = Ordered()
        session = session_for(model, gateway)
        async with asyncio.timeout(2):
            await session.process(TextFrame("call", 0, "go", True))
        assert gateway.calls.index(0) > gateway.calls.index(3)
        assert [m.tool_call_id for m in model.requests[-1] if m.role == "tool"] == [
            f"1-{i}" for i in range(6)
        ]
        await session.close()

    asyncio.run(scenario())


@pytest.mark.parametrize("write", [False, True])
def test_interruption_cancels_reads_and_preserves_dispatched_write(write):
    async def scenario():
        gateway = Gateway()
        model = Model(["write", "read"] if write else ["read", "read"])
        session = session_for(model, gateway)
        async with asyncio.timeout(2):
            pending = asyncio.create_task(session.process(TextFrame("call", 0, "go", True)))
            await gateway.started.wait()
            interrupt = asyncio.create_task(
                session.process(ControlFrame("call", 1, "user_turn_started"))
            )
            if write:
                await asyncio.sleep(0)
                gateway.release.set()
            await interrupt
            with pytest.raises(asyncio.CancelledError):
                await pending
            assert len(model.requests) == 1
            if write:
                assert gateway.calls == [0]
                assert not gateway.cancelled.is_set()
                _, assistant, result = session.context.history[0][1]
                assert assistant.tool_calls[0].call_id == result.tool_call_id == "1-0"
                assert result.content == '{"index":0}'
            else:
                assert gateway.cancelled.is_set()
                assert not session.context.history
            await session.close()
            assert not session.context.tool_keys

    asyncio.run(scenario())


def test_timeout_blocks_unknown_write_even_with_new_identifiers(monkeypatch):
    async def scenario():
        gateway = Gateway()
        processor = tools.ToolInvocationProcessor(gateway, gateway)
        context = PipelineContext("call", "agent")
        with pytest.raises(TimeoutError):
            await processor.process(
                ToolCallFrame("call", 0, "first", "book", "write", {"index": 1}, "a"), context
            )
        assert gateway.cancelled.is_set()
        with pytest.raises(RuntimeError, match="duplicate"):
            await processor.process(
                ToolCallFrame("call", 1, "next", "book", "write", {"index": 1}, "b"), context
            )
        assert gateway.calls == [1]

    monkeypatch.setattr(tools, "EXECUTION_SECONDS", 0.01)
    asyncio.run(scenario())


@pytest.mark.parametrize(("count", "rounds", "executions"), [(9, 5, 0), (1, 2, 2), (8, 5, 16)])
def test_tool_limits(count, rounds, executions):
    async def scenario():
        gateway = Gateway()
        gateway.release.set()
        session = session_for(Model(["read"] * count, True), gateway, rounds)
        with pytest.raises(RuntimeError, match="limit"):
            await session.process(TextFrame("call", 0, "go", True))
        assert len(gateway.calls) == executions
        await session.close()

    asyncio.run(scenario())


@pytest.mark.parametrize("expire", [False, True])
def test_authorization_never_dispatches_after_cancel_or_timeout(monkeypatch, expire):
    class Slow(Gateway):
        async def authorize_tool(self, **kwargs):
            self.started.set()
            await self.release.wait()
            return await super().authorize_tool(**kwargs)

    async def scenario():
        gateway = Slow()
        processor = tools.ToolInvocationProcessor(gateway, gateway)
        frame = ToolCallFrame("call", 0, "task", "book", "write", {"index": 0})
        async with asyncio.timeout(2):
            task = asyncio.create_task(processor.process(frame, PipelineContext("call", "agent")))
            await gateway.started.wait()
            if not expire:
                task.cancel()
            with pytest.raises(TimeoutError if expire else asyncio.CancelledError):
                await task
        assert not gateway.calls

    if expire:
        monkeypatch.setattr(tools, "AUTHORIZATION_SECONDS", 0.01)
    asyncio.run(scenario())


def test_concurrent_duplicate_rejected_before_authorization_and_session_isolated():
    async def scenario():
        gateway = Gateway()
        processor = tools.ToolInvocationProcessor(gateway, gateway)
        context = PipelineContext("call", "agent")
        async with asyncio.timeout(2):
            frame = ToolCallFrame("call", 0, "task", "book", "write", {"index": 1}, "original")
            pending = asyncio.create_task(processor.process(frame, context))
            await gateway.started.wait()
            with pytest.raises(RuntimeError, match="duplicate"):
                await processor.process(frame, context)
            gateway.release.set()
            await pending
            with pytest.raises(RuntimeError, match="duplicate"):
                await processor.process(
                    ToolCallFrame("call", 1, "other", "book", "write", {"index": 1}, "original"),
                    context,
                )
            await processor.process(
                ToolCallFrame("other", 0, "task", "book", "write", {"index": 1}, "original"),
                PipelineContext("other", "agent"),
            )
        assert gateway.calls == [1, 1]

    asyncio.run(scenario())


def test_knowledge_search_uses_live_session_scope_and_returns_excerpts():
    class SearchGateway(Gateway):
        async def authorize_tool(self, **kwargs):
            assert kwargs["session_id"] == "call"
            assert kwargs["session_generation"] == 7
            assert kwargs["tool_name"] == "search_knowledge"
            return await super().authorize_tool(**kwargs)

        async def execute(self, *, authorization, session_id, arguments, **kwargs):
            assert authorization.token == "grant"
            assert session_id == "call"
            assert arguments == {"query": "When does the desk open?"}
            self.calls.append("search_knowledge")
            return {"excerpts": [{"source_id": "faq", "text": "The desk opens at nine."}]}

    async def scenario():
        gateway = SearchGateway()
        processor = tools.ToolInvocationProcessor(gateway, gateway)
        context = PipelineContext("call", "agent", metadata={"session_generation": 7})
        frames = await processor.process(
            ToolCallFrame(
                "call",
                0,
                "lookup",
                "search_knowledge",
                "read",
                {"query": "When does the desk open?"},
                "provider-id",
            ),
            context,
        )
        assert isinstance(frames[0], ToolResultFrame)
        assert frames[0].result["excerpts"] == [
            {"source_id": "faq", "text": "The desk opens at nine."}
        ]
        assert gateway.calls == ["search_knowledge"]

    asyncio.run(scenario())
