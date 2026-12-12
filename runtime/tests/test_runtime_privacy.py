"""Tests for final-user-transcript anonymization."""

import asyncio

import pytest
from runtime.pipeline.contracts import PipelineContext, TextFrame
from runtime.privacy.processor import PIIAnonymizationProcessor, PrivacyProcessingError


class FakeAnalyzer:
    def __init__(self, *, fail: bool = False) -> None:
        self.fail = fail
        self.inputs: list[str] = []

    def analyze(self, text: str) -> list[str]:
        self.inputs.append(text)
        if self.fail:
            raise RuntimeError("analyzer unavailable")
        return ["PERSON"] if "Ada Lovelace" in text else []


class FakeAnonymizer:
    def anonymize(self, text: str, results: list[str]) -> str:
        for entity in results:
            text = text.replace("Ada Lovelace", f"<{entity}>")
        return text


def test_processor_anonymizes_final_user_transcript() -> None:
    async def scenario() -> None:
        analyzer = FakeAnalyzer()
        processor = PIIAnonymizationProcessor(analyzer, FakeAnonymizer())  # type: ignore[arg-type]
        frame = TextFrame(
            session_id="session-1",
            sequence=4,
            text="My name is Ada Lovelace.",
            is_final=True,
            role="user",
        )

        result = await processor.process(frame, PipelineContext("session-1", "agent-1"))

        assert len(result) == 1
        assert isinstance(result[0], TextFrame)
        assert result[0].text == "My name is <PERSON>."
        assert result[0].sequence == frame.sequence
        assert result[0].role == "user"
        assert analyzer.inputs == [frame.text]

    asyncio.run(scenario())


@pytest.mark.parametrize(
    "frame",
    [
        TextFrame("session-1", 1, "partial transcript", is_final=False, role="user"),
        TextFrame("session-1", 2, "assistant response", is_final=True, role="assistant"),
    ],
)
def test_processor_leaves_non_final_or_assistant_text_unchanged(frame: TextFrame) -> None:
    async def scenario() -> None:
        analyzer = FakeAnalyzer()
        processor = PIIAnonymizationProcessor(analyzer, FakeAnonymizer())  # type: ignore[arg-type]

        result = await processor.process(frame, PipelineContext("session-1", "agent-1"))

        assert result == (frame,)
        assert analyzer.inputs == []

    asyncio.run(scenario())


def test_processor_withholds_transcript_when_analyzer_fails() -> None:
    async def scenario() -> None:
        processor = PIIAnonymizationProcessor(
            FakeAnalyzer(fail=True),  # type: ignore[arg-type]
            FakeAnonymizer(),  # type: ignore[arg-type]
        )
        frame = TextFrame(
            session_id="session-1",
            sequence=5,
            text="Sensitive transcript",
            is_final=True,
            role="user",
        )

        with pytest.raises(PrivacyProcessingError):
            await processor.process(frame, PipelineContext("session-1", "agent-1"))

    asyncio.run(scenario())


def test_cancelled_inference_keeps_its_worker_until_native_completion() -> None:
    import threading
    from unittest.mock import Mock

    async def scenario() -> None:
        loop = asyncio.get_running_loop()
        entered = [asyncio.Event(), asyncio.Event()]
        release = threading.Event()
        calls: list[str] = []

        class BlockingAnalyzer(FakeAnalyzer):
            def __init__(self, index: int) -> None:
                super().__init__()
                self.index = index

            def analyze(self, text: str) -> list[str]:
                assert threading.current_thread().name.startswith("presidio")
                calls.append(text)
                loop.call_soon_threadsafe(entered[self.index].set)
                assert release.wait(3)
                return super().analyze(text)

        processor = PIIAnonymizationProcessor(
            Mock(wraps=BlockingAnalyzer(0)),
            Mock(wraps=FakeAnonymizer()),
            (Mock(wraps=BlockingAnalyzer(1)), Mock(wraps=FakeAnonymizer())),
        )

        async def run(sid: str) -> None:
            frame = TextFrame(sid, 0, sid, is_final=True, role="user")
            await processor.process(frame, PipelineContext(sid, "agent"))

        first = asyncio.create_task(run("a"))
        second = asyncio.create_task(run("b"))
        try:
            await asyncio.wait_for(asyncio.gather(*(e.wait() for e in entered)), 2)
            first.cancel()
            with pytest.raises(asyncio.CancelledError):
                await first
            waiting = asyncio.create_task(run("cancel-before-admission"))
            await asyncio.sleep(0)
            assert processor._available.empty()
            waiting.cancel()
            with pytest.raises(asyncio.CancelledError):
                await waiting
            assert await asyncio.wait_for(asyncio.to_thread(lambda: True), 1)
            release.set()
            await asyncio.wait_for(asyncio.gather(second, run("c")), 2)
            assert sorted(calls) == ["a", "b", "c"]
        finally:
            release.set()
            await processor.shutdown()

    asyncio.run(scenario())
