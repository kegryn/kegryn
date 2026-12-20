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


def test_transcript_replaces_interims_and_reconciles_final_segments():
    from runtime.context.aggregation import Transcript

    transcript = Transcript()
    transcript.update("wrong guess", final=False)
    assert not transcript.text
    for segment in ("a call", "a call tomorrow", "tomorrow", "at noon", "at noon"):
        transcript.update(segment, final=True)
    transcript.update("unconfirmed", final=False)
    assert transcript.text == "a call tomorrow at noon"
    with pytest.raises(ValueError):
        transcript.update("x" * 32769, final=True)


def test_budget_reserves_prompt_and_prunes_whole_turns():
    from runtime.context.history import prior_messages, remember

    history = []
    recent = (ModelMessage("user", "last"), ModelMessage("assistant", "reply"))
    remember(history, (ModelMessage("user", "x" * 16000),))
    remember(history, recent)
    assert prior_messages(history, ModelMessage("user", "y" * 10000)) == list(recent)


def test_barge_in_remembers_only_transmitted_chunks():
    from unittest.mock import Mock

    from runtime.frames.audio import AudioFrame
    from runtime.processors.output import AudioOutputProcessor
    from runtime.processors.tts import TTSProcessor
    from runtime.transports.output import AudioPlayback

    class Voice(Model):
        async def stream_generate(self, prompt, *, messages=(), **kwargs):
            self.requests.append(tuple(messages))
            yield TextDelta("First. Second.", is_final=True)

        async def synthesize(self, text, *, session_id, sequence):
            return AudioFrame(session_id, sequence, bytes(320), 8000, 1)

    async def scenario():
        voice = Voice()
        playback = AudioPlayback("one", Mock())
        pipeline = Pipeline(
            (
                LLMGenerationProcessor(voice),
                TTSProcessor(voice),
                AudioOutputProcessor(playback.output),
            )
        )
        session = RuntimeSession("one", "agent", pipeline)
        session.context.playback = playback
        ready = asyncio.Event()

        async def finish(sid):
            await playback.finish(sid)
            ready.set()

        session.context.metadata.update(
            audio_output_finish=finish, audio_output_flush=playback.flush
        )
        session.start()
        async with asyncio.timeout(2):
            for i in (0, 2):
                pending = asyncio.create_task(
                    session.process(TextFrame("one", i, "question", True))
                )
                await ready.wait()
                ready.clear()
                for _ in range(1 if i == 0 else 2):
                    playback.sent_samples += len(playback.outgoing.get_nowait())
                    playback.outgoing.task_done()
                if i == 0:
                    assert not session.context.history
                    await session.process(ControlFrame("one", 1, "user_turn_started"))
                    with pytest.raises(asyncio.CancelledError):
                        await pending
                    assert playback.outgoing.empty()
                else:
                    await pending
            assert [m.content for m in voice.requests[-1]] == ["question", "First.", "question"]
            assert session.context.history[-1][1][-1].content == "First. Second."
            await session.close()

    asyncio.run(scenario())


def test_duplicate_tool_id_preserves_only_the_completed_exchange():
    from runtime.frames.tools import ToolResultFrame
    from runtime.pipeline.context import PipelineContext
    from runtime.providers.contracts import ToolDefinition
    from runtime.providers.events import ToolCallEvent

    class Tools(Model):
        async def stream_generate(self, prompt, **kwargs):
            yield ToolCallEvent("same", "lookup", {})
            yield ToolCallEvent("same", "lookup", {})
            yield TextDelta("", True)

    async def scenario():
        executed = []

        async def emit(frame):
            executed.append(frame.provider_call_id)
            return (ToolResultFrame("one", 0, frame.task_id, "lookup", {"found": True}),)

        context = PipelineContext("one", "agent", emit=emit)
        context.metadata["agent_tools"] = (ToolDefinition("lookup", "lookup", "read", {}),)
        with pytest.raises(RuntimeError, match="duplicate tool call ID"):
            await LLMGenerationProcessor(Tools()).process(
                TextFrame("one", 0, "find", True), context
            )
        assert executed == ["same"]
        user, assistant, result = context.history[0][1]
        assert user.content == "find"
        assert assistant.tool_calls[0].call_id == result.tool_call_id == "same"

    asyncio.run(scenario())
