"""Conversation lifetime through the actual session and pipeline."""

import asyncio
from collections.abc import AsyncIterator, Sequence

import pytest
from runtime.context.conversation import ModelMessage
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.llm import LLMGenerationProcessor
from runtime.providers.events import TextDelta
from runtime.sessions.session import RuntimeSession


class Model:
    def __init__(self) -> None:
        self.requests: list[tuple[ModelMessage, ...]] = []
        self.started = asyncio.Event()
        self.cancelled = asyncio.Event()

    async def generate(self, prompt: str, *, session_id: str, agent_id: str) -> str:
        raise AssertionError("expected streaming")

    async def stream_generate(
        self, prompt: str, *, messages: Sequence[ModelMessage] = (), **kwargs: object
    ) -> AsyncIterator[TextDelta]:
        assert prompt.startswith("question")
        self.requests.append(tuple(messages))
        if prompt == "question truncated":
            yield TextDelta("unfinished")
            return
        if prompt == "question pending":
            yield TextDelta("unfinished")
            self.started.set()
            try:
                await asyncio.Future[None]()
            finally:
                self.cancelled.set()
        yield TextDelta("answer", is_final=True)


def test_history_bounds_and_isolation() -> None:
    async def scenario() -> None:
        model = Model()
        pipeline = Pipeline((LLMGenerationProcessor(model),))
        first = RuntimeSession("one", "agent", pipeline)
        second = RuntimeSession("two", "agent", pipeline)
        first.start()
        second.start()
        first.context.metadata["agent_instructions"] = "private instructions"
        for i in range(10):
            await first.process(TextFrame("one", i, f"question {i}", True))
        assert model.requests[-1] == tuple(
            message
            for i in range(1, 9)
            for message in (
                ModelMessage("user", f"question {i}"),
                ModelMessage("assistant", "answer"),
            )
        ) + (ModelMessage("user", "question 9"),)
        await second.process(TextFrame("two", 0, "question other", True))
        assert not model.requests[-1]
        with pytest.raises(RuntimeError, match="without a final event"):
            await first.process(TextFrame("one", 10, "question truncated", True))
        assert first.context.history[-1][1][0].content == "question 9"
        await first.process(TextFrame("one", 11, "question" + "é" * 17000, True))
        assert not first.context.history
        await first.close()
        await second.close()
        assert not second.context.history

    asyncio.run(scenario())


@pytest.mark.parametrize("hangup", [False, True])
def test_interrupted_turn_is_never_committed(hangup: bool) -> None:
    async def scenario() -> None:
        model = Model()
        session = RuntimeSession("one", "agent", Pipeline((LLMGenerationProcessor(model),)))
        session.start()
        await session.process(TextFrame("one", 0, "question 0", True))
        pending = asyncio.create_task(
            session.process(TextFrame("one", 1, "question pending", True))
        )
        async with asyncio.timeout(3):
            await model.started.wait()
            if hangup:
                await session.close()
            else:
                await session.process(ControlFrame("one", 2, "user_turn_started"))
                await session.process(TextFrame("one", 3, "question 3", True))
                assert [m.content for m in model.requests[-1]] == [
                    "question 0",
                    "answer",
                    "question 3",
                ]
            with pytest.raises(asyncio.CancelledError):
                await pending
            assert model.cancelled.is_set()
            await session.close()
            assert not session.context.history
            with pytest.raises(RuntimeError, match="not active"):
                await session.process(TextFrame("one", 4, "question late", True))

    asyncio.run(scenario())
