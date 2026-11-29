"""Tests for final-user-transcript anonymization."""

import asyncio

import pytest

from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.processors.privacy import PIIAnonymizationProcessor, PrivacyProcessingError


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
