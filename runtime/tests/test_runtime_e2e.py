"""End-to-end tests for runtime orchestration and authorized tool execution."""

import asyncio
from collections.abc import AsyncIterator, Mapping
from datetime import UTC, datetime, timedelta

from runtime.agents.model import Agent, AgentConfig
from runtime.context.conversation import ModelMessage
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.frames.tools import ToolCallFrame, ToolResultFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.pipeline.processor import Processor
from runtime.processors.llm import LLMGenerationProcessor
from runtime.processors.stt import STTProcessor
from runtime.processors.tools import ToolInvocationProcessor
from runtime.providers.contracts import ToolAuthorization, ToolDefinition
from runtime.providers.events import TextDelta, ToolCallEvent, TranscriptEvent
from runtime.runtime import Runtime
from runtime.telemetry.metrics import HistogramSnapshot, MetricRegistry


class RecordingProcessor(Processor):
    def __init__(self) -> None:
        self.frames: list[Frame] = []

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        self.frames.append(frame)
        return (frame,)


class FakeAuthorizer:
    def __init__(self) -> None:
        self.requests: list[dict[str, str]] = []

    async def authorize_tool(self, **kwargs: str) -> ToolAuthorization:
        self.requests.append(kwargs)
        return ToolAuthorization(
            token="one-time-token",
            expires_at=datetime.now(UTC) + timedelta(seconds=15),
        )


class FakeGateway:
    def __init__(self) -> None:
        self.calls: list[dict[str, object]] = []

    async def execute(self, **kwargs: object) -> Mapping[str, object]:
        self.calls.append(kwargs)
        return {"status": "ok", "value": "done"}


def test_runtime_connects_agent_session_and_telemetry() -> None:
    async def scenario() -> None:
        runtime = Runtime()
        processor = RecordingProcessor()
        agent = Agent(AgentConfig(agent_id="agent-1", name="Assistant"))
        await runtime.register_agent(agent, Pipeline((processor,)))
        await runtime.start()

        session = await runtime.create_session("call-1", agent.agent_id)
        frame = AudioFrame(
            session_id="call-1",
            sequence=0,
            data=b"pcm-audio",
            sample_rate=16000,
            channels=1,
        )
        assert await runtime.process("call-1", frame) == (frame,)
        assert processor.frames == [frame]
        assert (
            runtime.metrics.counter(
                "runtime_frames_processed_total", {"frame_type": "AudioFrame"}
            ).value
            == 1
        )
        assert runtime.metrics.gauge("runtime_sessions_active").value == 1
        assert session.last_sequence == 0

        await runtime.close_session("call-1")
        assert runtime.metrics.gauge("runtime_sessions_active").value == 0
        await runtime.close()
        assert not runtime.started

    asyncio.run(scenario())


def test_tool_invocation_requires_authorization_and_returns_result() -> None:
    async def scenario() -> None:
        authorizer = FakeAuthorizer()
        gateway = FakeGateway()
        pipeline = Pipeline((ToolInvocationProcessor(authorizer, gateway),))
        frame = ToolCallFrame(
            session_id="call-2",
            sequence=7,
            task_id="task-1",
            tool_name="calendar",
            operation="create_event",
            arguments={"title": "Planning"},
        )
        metrics = MetricRegistry()
        context = PipelineContext(session_id="call-2", agent_id="agent-2")
        context.metrics = metrics
        result = await pipeline.process(frame, context)
        assert len(authorizer.requests) == 1
        assert authorizer.requests[0] == {
            "call_id": "call-2",
            "session_id": "call-2",
            "organization_id": "",
            "session_generation": 0,
            "arguments": {"title": "Planning"},
            "agent_id": "agent-2",
            "task_id": "task-1",
            "tool_name": "calendar",
            "operation": "create_event",
        }
        assert len(gateway.calls) == 1
        assert isinstance(result[0], ToolResultFrame)
        assert result[0].result == {"status": "ok", "value": "done"}
        samples = {sample.name: sample for sample in metrics.snapshot()}
        authorization = samples["runtime_tool_authorization_seconds"].value
        execution = samples["runtime_tool_execution_seconds"].value
        assert isinstance(authorization, HistogramSnapshot)
        assert isinstance(execution, HistogramSnapshot)
        assert authorization.count == 1
        assert execution.count == 1
        assert samples["runtime_tool_executions_total"].value == 1
        await pipeline.close()

    asyncio.run(scenario())


def test_tool_gateway_is_not_called_when_authorization_fails() -> None:
    async def scenario() -> None:
        class DeniedAuthorizer:
            async def authorize_tool(self, **kwargs: str) -> ToolAuthorization:
                raise RuntimeError("authorization denied")

        gateway = FakeGateway()
        pipeline = Pipeline((ToolInvocationProcessor(DeniedAuthorizer(), gateway),))
        frame = ToolCallFrame(
            session_id="call-3",
            sequence=1,
            task_id="task-3",
            tool_name="payments",
            operation="refund",
            arguments={"transaction_id": "tx-1"},
        )
        try:
            await pipeline.process(
                frame,
                PipelineContext(session_id="call-3", agent_id="agent-3"),
            )
        except RuntimeError as error:
            assert "authorization denied" in str(error)
        else:
            raise AssertionError("tool invocation proceeded without authorization")
        assert gateway.calls == []
        await pipeline.close()

    asyncio.run(scenario())


def test_llm_tool_call_executes_and_continues_with_tool_result() -> None:
    async def scenario() -> None:
        class ToolCallingModel:
            def __init__(self) -> None:
                self.requests: list[tuple[ModelMessage, ...]] = []

            async def stream_generate(
                self,
                prompt: str,
                *,
                session_id: str,
                agent_id: str,
                tools: tuple[ToolDefinition, ...] = (),
                messages: tuple[ModelMessage, ...] = (),
            ) -> AsyncIterator[TextDelta | ToolCallEvent]:
                self.requests.append(tuple(messages))
                if len(self.requests) == 3:
                    assert [m.role for m in messages] == [
                        "user",
                        "assistant",
                        "tool",
                        "assistant",
                        "user",
                    ]
                    assert messages[1].tool_calls[0].call_id == messages[2].tool_call_id
                    assert messages[3].content == "The calendar is clear."
                    yield TextDelta("Yes.", is_final=True)
                    return
                if len(self.requests) == 1:
                    assert tools[0].name == "calendar_lookup"
                    yield ToolCallEvent(
                        call_id="provider-call-9",
                        name="calendar_lookup",
                        arguments={"date": "2026-11-25"},
                    )
                    yield TextDelta("", is_final=True)
                    return

                assert messages[-1].role == "tool"
                assert messages[-1].tool_call_id == "provider-call-9"
                assert messages[-1].name == "calendar_lookup"
                assert '"value":"done"' in messages[-1].content
                yield TextDelta("The calendar is clear.")
                yield TextDelta("", is_final=True)

        class FrameCollector(Processor):
            def __init__(self) -> None:
                self.frames: list[Frame] = []

            async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
                self.frames.append(frame)
                return (frame,)

        model = ToolCallingModel()
        authorizer = FakeAuthorizer()
        gateway = FakeGateway()
        collector = FrameCollector()
        pipeline = Pipeline(
            (
                LLMGenerationProcessor(model),  # type: ignore[arg-type]
                ToolInvocationProcessor(authorizer, gateway),
                collector,
            )
        )
        context = PipelineContext(session_id="call-9", agent_id="agent-9")
        metrics = MetricRegistry()
        context.metrics = metrics
        context.metadata["agent_tools"] = (
            ToolDefinition(
                name="calendar_lookup",
                description="Look up calendar events.",
                operation="list_events",
                parameters={
                    "type": "object",
                    "properties": {"date": {"type": "string"}},
                    "required": ["date"],
                    "additionalProperties": False,
                },
            ),
        )
        await pipeline.process(
            TextFrame(
                session_id="call-9",
                sequence=4,
                text="Check my calendar",
                is_final=True,
                role="user",
            ),
            context,
        )

        assert len(gateway.calls) == 1
        assert authorizer.requests[0]["task_id"] == "call-9:4:0:0"
        assert authorizer.requests[0]["task_id"] != "provider-call-9"
        assert any(
            isinstance(frame, TextFrame)
            and frame.role == "assistant"
            and frame.text == "The calendar is clear."
            for frame in collector.frames
        )
        assert len(model.requests) == 2
        assert model.requests[1][-1].tool_call_id == "provider-call-9"
        samples = {sample.name: sample for sample in metrics.snapshot()}
        llm_latency = samples["runtime_provider_request_seconds"].value
        first_output = samples["runtime_provider_time_to_first_output_seconds"].value
        assert isinstance(llm_latency, HistogramSnapshot)
        assert isinstance(first_output, HistogramSnapshot)
        assert llm_latency.count == 2
        assert first_output.count == 2
        await pipeline.process(TextFrame("call-9", 5, "Really?", True), context)
        assert len(model.requests) == 3
        assert len(gateway.calls) == 1
        await pipeline.close()

    asyncio.run(scenario())


def test_expired_tool_authorization_never_reaches_gateway() -> None:
    async def scenario() -> None:
        class ExpiredAuthorizer:
            async def authorize_tool(self, **kwargs: str) -> ToolAuthorization:
                return ToolAuthorization(
                    token="expired-token",
                    expires_at=datetime.now(UTC) - timedelta(seconds=1),
                )

        gateway = FakeGateway()
        processor = ToolInvocationProcessor(ExpiredAuthorizer(), gateway)
        frame = ToolCallFrame(
            session_id="call-expired",
            sequence=1,
            task_id="task-expired",
            tool_name="calendar",
            operation="read",
            arguments={},
        )
        try:
            await processor.process(
                frame,
                PipelineContext(session_id="call-expired", agent_id="agent-expired"),
            )
        except RuntimeError as error:
            assert "invalid or expired" in str(error)
        else:
            raise AssertionError("expired authorization was accepted")
        assert gateway.calls == []

    asyncio.run(scenario())


def test_stt_processor_records_provider_request_metrics() -> None:
    async def scenario() -> None:
        class Recognizer:
            async def stream_transcribe(
                self,
                audio: AsyncIterator[bytes],
                *,
                sample_rate: int,
                channels: int = 1,
            ) -> AsyncIterator[TranscriptEvent]:
                assert sample_rate == 16000
                assert channels == 1
                chunks = [chunk async for chunk in audio]
                assert b"".join(chunks) == b"pcm"
                yield TranscriptEvent(
                    text="hello",
                    is_final=True,
                )

        metrics = MetricRegistry()
        context = PipelineContext(session_id="call-stt-metrics", agent_id="agent-stt")
        context.metrics = metrics
        processor = STTProcessor(Recognizer())  # type: ignore[arg-type]
        audio = AudioFrame(
            session_id=context.session_id,
            sequence=0,
            data=b"pcm",
            sample_rate=16000,
            channels=1,
        )
        await processor.process(audio, context)
        result = await processor.process(
            ControlFrame(
                session_id=context.session_id,
                sequence=1,
                action="user_turn_ended",
            ),
            context,
        )
        assert len(result) == 2
        samples = {sample.name: sample for sample in metrics.snapshot()}
        assert samples["runtime_provider_requests_total"].value == 1
        latency = samples["runtime_provider_request_seconds"].value
        assert isinstance(latency, HistogramSnapshot)
        assert latency.count == 1
        await processor.close()

    asyncio.run(scenario())


def test_stt_reconnects_once_with_complete_short_prefix():
    async def scenario():
        attempts = []

        class Recognizer:
            async def stream_transcribe(self, audio, **kwargs):
                chunks = []
                attempts.append(chunks)
                async for chunk in audio:
                    chunks.append(chunk)
                    if len(attempts) == 1:
                        raise ConnectionError("disconnected")
                yield TranscriptEvent("recovered", is_final=True)

        processor = STTProcessor(Recognizer())
        context = PipelineContext("call", "agent")
        for seq, data in enumerate((b"first", b"second")):
            await processor.process(AudioFrame("call", seq, data, 8000, 1), context)
        result = await processor.process(ControlFrame("call", 2, "user_turn_ended"), context)
        assert attempts == [[b"first"], [b"first", b"second"]]
        assert result[0].text == "recovered"
        await processor.close()

    asyncio.run(scenario())


def test_stt_premature_end_drops_broken_turn_and_recovers():
    async def scenario():
        calls = []
        disconnected = asyncio.Event()

        class Recognizer:
            async def stream_transcribe(self, audio, **kwargs):
                calls.append(1)
                if len(calls) == 2:
                    disconnected.set()
                if len(calls) <= 2:
                    return
                assert [item async for item in audio] == [b"fresh"]
                yield TranscriptEvent("ok", is_final=True)

        processor = STTProcessor(Recognizer())
        ctx = PipelineContext("call", "agent")
        await processor.process(AudioFrame("call", 0, b"start", 8000, 1), ctx)
        await asyncio.wait_for(disconnected.wait(), 1)
        try:
            await processor.process(AudioFrame("call", 1, b"middle", 8000, 1), ctx)
        except ConnectionError:
            pass
        else:
            raise AssertionError("early EOF not detected")
        await processor.process(AudioFrame("call", 2, b"tail", 8000, 1), ctx)
        end = ControlFrame("call", 3, "user_turn_ended")
        assert await processor.process(end, ctx) == (end,)
        await processor.process(AudioFrame("call", 4, b"fresh", 8000, 1), ctx)
        result = await processor.process(ControlFrame("call", 5, "user_turn_ended"), ctx)
        assert result[0].text == "ok" and len(calls) == 3
        await processor.close()

    asyncio.run(scenario())


def test_stt_backpressure_cancels_wedged_provider():
    async def scenario():
        entered = asyncio.Event()
        closed = asyncio.Event()

        class Recognizer:
            async def stream_transcribe(self, audio, **kwargs):
                try:
                    entered.set()
                    await asyncio.Future()
                    yield TranscriptEvent("unreachable", is_final=True)
                finally:
                    closed.set()

        processor = STTProcessor(Recognizer(), max_pending_chunks=1)
        ctx = PipelineContext("call", "agent")
        await processor.process(AudioFrame("call", 0, b"first", 8000, 1), ctx)
        await entered.wait()
        try:
            await processor.process(AudioFrame("call", 1, b"overflow", 8000, 1), ctx)
        except BufferError:
            assert closed.is_set()
        else:
            raise AssertionError("queue overflow went unreported")
        await processor.on_session_end("call")
        await processor.close()

    asyncio.run(asyncio.wait_for(scenario(), 1))


def test_stt_disconnect_after_transcript_never_replays_or_emits_fragment():
    async def scenario():
        calls = []

        class Recognizer:
            async def stream_transcribe(self, audio, **kwargs):
                calls.append(1)
                await anext(audio)
                yield TranscriptEvent("transfer", is_final=True)
                raise ConnectionError("provider disconnected")

        processor = STTProcessor(Recognizer())
        ctx = PipelineContext("call", "agent")
        await processor.process(AudioFrame("call", 0, b"speech", 8000, 1), ctx)
        try:
            await processor.process(ControlFrame("call", 1, "user_turn_ended"), ctx)
        except ConnectionError:
            assert len(calls) == 1
        else:
            raise AssertionError("fragment was accepted")
        await processor.close()

    asyncio.run(scenario())
