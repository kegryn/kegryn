"""Tests for final-user-transcript anonymization."""

import asyncio

import pytest
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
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
        await processor.shutdown()

    asyncio.run(scenario())


@pytest.mark.parametrize(
    "frame",
    [
        TextFrame("session-1", 1, "partial transcript", is_final=False, role="user"),
        TextFrame("session-1", 2, "assistant response", is_final=True, role="assistant"),
    ],
)
def test_processor_withholds_partials_and_checks_assistant_text(frame: TextFrame) -> None:
    async def scenario() -> None:
        analyzer = FakeAnalyzer()
        processor = PIIAnonymizationProcessor(analyzer, FakeAnonymizer())  # type: ignore[arg-type]

        result = await processor.process(frame, PipelineContext("session-1", "agent-1"))

        assert result == ((frame,) if frame.is_final else ())
        assert analyzer.inputs == ([frame.text] if frame.is_final else [])
        await processor.shutdown()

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
        await processor.shutdown()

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
            batch_size=1,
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


def test_deadline_covers_admission_and_keeps_busy_worker_reserved():
    import threading

    class SlowAnalyzer(FakeAnalyzer):
        def analyze(self, text):
            self.inputs.append(text)
            release.wait(3)
            return []

    release = threading.Event()

    async def scenario():
        analyzer = SlowAnalyzer()
        processor = PIIAnonymizationProcessor(analyzer, FakeAnonymizer(), timeout_ms=50)
        try:
            for text in ("private first", "private queued"):
                with pytest.raises(PrivacyProcessingError) as error:
                    await asyncio.wait_for(processor.sanitize(text), 1)
                assert text not in str(error.value)
                assert processor._available.empty()
            assert analyzer.inputs == ["private first"]
            assert not processor._pending
            release.set()
            assert await processor.sanitize("ready") == "ready"
        finally:
            release.set()
            await processor.shutdown()

    asyncio.run(scenario())


@pytest.fixture(scope="module")
def engines():
    from runtime.privacy import PresidioAnalyzer, PresidioAnonymizer, PrivacyConfig

    config = PrivacyConfig()
    return PresidioAnalyzer(config), PresidioAnonymizer(config)


@pytest.mark.parametrize(
    ("text", "private"),
    [
        ("Reach me at jane dot smith at example dot com", "jane"),
        ("mail hello@acme.internal", "hello"),
        ("one two three, four five six seven", "four"),
        ("My phone number is double five three two eight", "five"),
        ("My PIN is nine eight one two", "nine"),
        ("my password is orange boat!", "orange"),
        ("Authorization: Bearer synthetic.opaque_token", "synthetic"),
        ("sk-test0123456789abcdefgh", "test012345"),
        ("lm_org_abcdefgh_abcdefghijklmnopqrstuvwxyz0123456789abcdefg", "lm_org_"),
        ("eyJheader.eyJpayload.signature", "signature"),
        ("123-45-6789", "6789"),
        ("4111 1111 1111 1111", "4111"),
        ("my verification code is 9217", "9217"),
        ("My code is four five one two", "five"),
        ("token=opaque-value", "opaque"),
        ("talk to jane dot smith @ example dot com", "jane"),
        ("email jane at example.com", "jane"),
        ("home address is 12 Alpine Road", "alpine"),
    ],
)
def test_presidio_leakage(engines, text, private):
    analyzer, anonymizer = engines
    result = anonymizer.anonymize(text, analyzer.analyze(text))
    assert private not in result.lower()


def test_privacy_boundaries_include_tool_continuations_and_split_tts(engines, caplog):
    from datetime import UTC, datetime, timedelta

    from runtime.frames.audio import AudioFrame
    from runtime.frames.control import ControlFrame
    from runtime.pipeline.pipeline import build_voice_pipeline
    from runtime.providers.contracts import ToolAuthorization, ToolDefinition
    from runtime.providers.events import TextDelta, ToolCallEvent, TranscriptEvent
    from runtime.telemetry.metrics import MetricRegistry
    from runtime.telemetry.tracing import Tracer

    async def scenario():
        privacy = PIIAnonymizationProcessor(*engines)
        seen = []
        spoken = []

        class Providers:
            async def stream_transcribe(self, audio, **kwargs):
                assert [part async for part in audio]
                yield TranscriptEvent("temporary private draft", False)
                yield TranscriptEvent("Please email jane dot doe", True)
                yield TranscriptEvent("at example dot com", True)

            async def stream_generate(self, prompt, **kwargs):
                seen.append((prompt, kwargs["messages"]))
                if len(seen) == 1:
                    yield ToolCallEvent(
                        "call-1",
                        "lookup",
                        {"query": "john@example.org", "nested": [{"apiKey": "private-key"}]},
                    )
                    yield TextDelta("", True)
                else:
                    yield TextDelta("Your pass")
                    yield TextDelta("word is moon")
                    yield TextDelta("light.", True)

            async def authorize_tool(self, **kwargs):
                seen.append(kwargs["arguments"])
                return ToolAuthorization("internal-only", datetime.now(UTC) + timedelta(seconds=15))

            async def execute(self, **kwargs):
                seen.append(kwargs["arguments"])
                return {
                    "result": [
                        {"access_token": "private-result", "pin": 4321, "note": "amy@example.org"}
                    ]
                }

            async def synthesize(self, text, *, session_id, sequence):
                spoken.append(text)
                return AudioFrame(session_id, sequence, bytes(320), 8000, 1)

        async def output(frame):
            pass

        providers = Providers()
        pipeline = build_voice_pipeline(
            providers,
            providers,
            providers,
            output,
            privacy_processor=privacy,
            tool_authorizer=providers,
            tool_gateway=providers,
        )
        metrics = MetricRegistry()
        spans = []
        tracer = Tracer(spans.append)
        pipeline.configure_telemetry(metrics, tracer)
        context = PipelineContext("session", "agent", metrics=metrics)
        context.metadata["agent_tools"] = (ToolDefinition("lookup", "lookup", "read", {}),)
        try:
            await pipeline.process(AudioFrame("session", 0, bytes(320), 8000, 1), context)
            await pipeline.process(ControlFrame("session", 1, "user_turn_ended"), context)
            assert "<EMAIL_ADDRESS>" in seen[0][0]
            assert len(seen) == 4
            assert seen[1] == seen[2]
            assert seen[1]["nested"][0]["apiKey"] == "<CREDENTIAL>"
            assert context.history and spoken
            assert "<CREDENTIAL>" in "".join(spoken)
            data = repr(
                (
                    seen,
                    spoken,
                    context.history,
                    metrics.snapshot(),
                    [(s.name, s.attributes, s.error_type) for s in spans],
                    caplog.text,
                )
            ).lower()
            for secret in (
                "temporary private draft",
                "jane",
                "john@",
                "amy@",
                "private-key",
                "private-result",
                "4321",
                "moonlight",
                "internal-only",
            ):
                assert secret not in data
        finally:
            await pipeline.close()
            await privacy.shutdown()

    asyncio.run(scenario())


def test_privacy_failure_does_not_emit_streamed_prefix_or_commit_history():
    from runtime.pipeline.pipeline import build_voice_pipeline
    from runtime.providers.events import TextDelta

    class RejectReply(FakeAnalyzer):
        def analyze(self, text):
            if "confidential" in text:
                raise ValueError(text)
            return []

    class Model:
        async def stream_generate(self, *args, **kwargs):
            yield TextDelta("First sentence. ")
            yield TextDelta("confidential", True)

    async def scenario():
        processor = PIIAnonymizationProcessor(RejectReply(), FakeAnonymizer())
        context = PipelineContext("sid", "agent")
        pipeline = build_voice_pipeline(None, Model(), None, None, privacy_processor=processor)
        try:
            with pytest.raises(PrivacyProcessingError) as error:
                await pipeline.process(TextFrame("sid", 1, "hello", True), context)
            assert "confidential" not in str(error.value)
            assert not context.history
        finally:
            await pipeline.close()
            await processor.shutdown()

    asyncio.run(scenario())


def test_payload_limits_and_non_sensitive_values(engines):
    async def scenario():
        privacy = PIIAnonymizationProcessor(*engines)
        try:
            values = {"state": "active", "options": [None, True, 3, "please call back"]}
            assert await privacy.payload(values) == values
            with pytest.raises(PrivacyProcessingError):
                await privacy.payload({"private@example.com": "data"})
            with pytest.raises(PrivacyProcessingError):
                await privacy.sanitize("a" * (privacy.MAX_TEXT + 1))
        finally:
            await privacy.shutdown()

    asyncio.run(scenario())


def test_batched_results_preserve_document_isolation(engines):
    async def scenario():
        analyzer, anonymizer = engines
        texts = [f"item {i} contact agent{i}@example.org" for i in range(12)]
        expected = [anonymizer.anonymize(t, analyzer.analyze(t)) for t in texts]
        assert all("@" not in t for t in expected)
        processor = PIIAnonymizationProcessor(*engines)
        try:
            assert await asyncio.gather(*map(processor.sanitize, texts)) == expected
        finally:
            await processor.shutdown()

    asyncio.run(scenario())


def test_incomplete_batch_withholds_every_result():
    class Incomplete(FakeAnalyzer):
        def analyze_batch(self, texts):
            return [[]]

    async def scenario():
        processor = PIIAnonymizationProcessor(Incomplete(), FakeAnonymizer())
        try:
            results = await asyncio.gather(
                processor.sanitize("secret one"),
                processor.sanitize("secret two"),
                return_exceptions=True,
            )
            assert all(
                isinstance(r, PrivacyProcessingError) and "secret" not in str(r) for r in results
            )
            assert await processor.sanitize("ready") == "ready"
        finally:
            await processor.shutdown()

    asyncio.run(scenario())


def test_parallel_tool_reads_redact_every_call_before_dispatch(engines):
    from runtime.frames.tools import ToolCallFrame, ToolReadBatch

    async def scenario():
        privacy = PIIAnonymizationProcessor(*engines)
        try:
            calls = tuple(
                ToolCallFrame(
                    "call",
                    i,
                    str(i),
                    "lookup",
                    "read",
                    {"items": [{"token": "private-value", "text": "me@example.com"}]},
                )
                for i in range(2)
            )
            batch = ToolReadBatch("call", 0, calls)
            (clean,) = await privacy.process(batch, PipelineContext("call", "agent"))
            assert [call.task_id for call in clean.calls] == ["0", "1"]
            assert "private-value" not in repr(clean)
            assert "me@example.com" not in repr(clean)
        finally:
            await privacy.shutdown()

    asyncio.run(scenario())


def test_developer_and_paid_calls_share_engines_without_sharing_redaction_policy(engines):
    from runtime.privacy.processor import CredentialProcessor

    async def run():
        paid = PIIAnonymizationProcessor(*engines)
        developer = CredentialProcessor(paid)
        try:
            email = "person@example.org"
            public, protected = await asyncio.gather(
                developer.sanitize(email), paid.sanitize(email)
            )
            assert public == email
            assert email not in protected
            for processor in (developer, paid):
                assert "sensitive" not in await processor.sanitize("password is sensitive")
                payload = await processor.payload({"email": email, "api_key": "sensitive"})
                assert payload["api_key"] == "<CREDENTIAL>"
                assert payload["email"] == (email if processor is developer else "<PII>")
        finally:
            await paid.shutdown()

    asyncio.run(run())
