"""Turn trace boundaries, provider usage, queue pressure and media clocks."""

import asyncio
from unittest.mock import Mock

import pytest
from prometheus_client import CollectorRegistry, generate_latest
from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.pipeline.pipeline import Pipeline, build_voice_pipeline
from runtime.providers.events import TextDelta, TranscriptEvent
from runtime.sessions.session import RuntimeSession
from runtime.telemetry.export import RuntimeCollector
from runtime.telemetry.metrics import MetricRegistry
from runtime.telemetry.tracing import Tracer, current_trace_context
from runtime.telemetry.usage import ProviderUsage, load_rates
from runtime.transports.input import AudioInput
from runtime.transports.rtp import MediaLeg


class Voice:
    async def stream_transcribe(self, audio, **kwargs):
        async for _ in audio:
            pass
        yield TranscriptEvent("private question", True)

    async def stream_generate(self, prompt, **kwargs):
        yield TextDelta("private answer.")
        yield TextDelta.completed(40, 10)

    async def stream_synthesize(self, text, *, session_id, sequence):
        yield AudioFrame(session_id, sequence, bytes(320), 8000, 1)


def test_turn_trace_usage_and_export(tmp_path):
    path = tmp_path / "prices.json"
    assert load_rates(path) == {}
    path.write_text('{"openai/model":{"input_tokens":0.000001,"output_tokens":0.000002}}')
    prices = load_rates(path)

    async def scenario():
        metrics = MetricRegistry()
        spans = []
        voice = Voice()

        async def deliver(audio):
            pass

        pipeline = build_voice_pipeline(voice, voice, voice, deliver)
        pipeline.usage = {
            "stt": ProviderUsage("deepgram", "private model"),
            "llm": ProviderUsage("openai", "model", prices["openai/model"]),
            "tts": ProviderUsage("openai", "private model"),
        }
        pipeline.configure_telemetry(metrics, Tracer(spans.append))
        session = RuntimeSession("private call", "private agent", pipeline)
        session.context.metrics = metrics
        session.start()
        for i in (0, 3):
            await session.process(ControlFrame("private call", i, "user_turn_started"))
            await session.process(AudioFrame("private call", i + 1, bytes(320), 8000, 1))
            await asyncio.create_task(
                session.process(ControlFrame("private call", i + 2, "user_turn_ended"))
            )
        await session.close()
        await pipeline.close()
        turns = [s for s in spans if s.name == "runtime.turn"]
        assert len(turns) == 2 and turns[0].context.trace_id != turns[1].context.trace_id
        assert all(
            any(s.context.parent_span_id == turn.context.span_id for s in spans) for turn in turns
        )
        assert current_trace_context() is None
        samples = metrics.snapshot()
        usage = {
            dict(s.labels)["unit"]: s.value
            for s in samples
            if s.name == "runtime_provider_usage_total"
        }
        assert usage == {
            "audio_seconds": 0.04,
            "characters": 30,
            "input_tokens": 80,
            "output_tokens": 20,
        }
        assert sum(
            s.value for s in samples if s.name == "runtime_provider_estimated_cost_usd_total"
        ) == pytest.approx(0.00012)
        registry = CollectorRegistry()
        registry.register(RuntimeCollector(metrics))
        rendered = generate_latest(registry)
        assert b'priced="no"' in rendered
        assert b"private" not in rendered and "private" not in repr(spans)
        assert b"runtime_provider_stream_wait_seconds_count" in rendered

    asyncio.run(scenario())


def test_invalid_rate_rejected(tmp_path):
    path = tmp_path / "prices.json"
    path.write_text('{"a/b":{"input_tokens":NaN}}')
    with pytest.raises(ValueError):
        load_rates(path)


def test_playback_counts_only_starvation_after_start():
    async def scenario():
        metrics = MetricRegistry()
        leg = MediaLeg("s", Mock(spec=AudioInput), metrics)
        playback = leg.playback
        leg._observe_playback()
        await playback.output(AudioFrame("s", 0, bytes(320), 8000, 1))
        leg._observe_playback()
        playback.outgoing.get_nowait()
        playback.outgoing.task_done()
        playback.playing = True
        leg._observe_playback()
        leg._observe_playback()
        await playback.finish("s")
        leg._observe_playback()
        playback.discard()
        leg._observe_playback()
        assert metrics.counter("runtime_playback_underruns_total").value == 1
        assert metrics.counter("runtime_playback_underrun_seconds_total").value == pytest.approx(
            0.04
        )

    asyncio.run(scenario())


def test_openai_reports_usage_once_on_completion():
    import httpx
    from runtime.providers.openai.llm import OpenAILanguageModel

    async def scenario():
        def respond(request):
            return httpx.Response(
                200,
                content=(
                    b'data: {"type":"response.output_text.delta","delta":"OK"}\n\n'
                    b'data: {"type":"response.completed","response":{"usage":'
                    b'{"input_tokens":13,"output_tokens":7}}}\n\n'
                ),
            )

        async with httpx.AsyncClient(
            base_url="https://api.openai.com/v1", transport=httpx.MockTransport(respond)
        ) as client:
            model = OpenAILanguageModel("key", model="test", client=client)
            events = [
                event
                async for event in model.stream_generate("hello", session_id="s", agent_id="a")
            ]
            assert events == [TextDelta("OK"), TextDelta.completed(13, 7)]

    asyncio.run(scenario())


def test_otel_turn_keeps_parent_and_sanitizes_failure(monkeypatch):
    from opentelemetry import trace
    from opentelemetry.sdk.trace import TracerProvider
    from opentelemetry.sdk.trace.export import SimpleSpanProcessor
    from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter
    from runtime.pipeline.processor import Processor
    from runtime.telemetry.tracing import PipelineTracer

    class Fail(Processor):
        async def process(self, frame, context):
            if frame.action == "user_turn_ended":
                raise ValueError("private content")
            return (frame,)

    exporter = InMemorySpanExporter()
    provider = TracerProvider(shutdown_on_exit=False)
    provider.add_span_processor(SimpleSpanProcessor(exporter))
    monkeypatch.setattr(trace, "get_tracer", provider.get_tracer)

    async def scenario():
        with provider.get_tracer("test").start_as_current_span("admit") as parent:
            session = RuntimeSession(
                "private user", "agent", Pipeline((Fail(),), tracer=PipelineTracer())
            )
        session.start()
        await session.process(ControlFrame("private user", 0, "user_turn_started"))
        with pytest.raises(ValueError):
            await asyncio.create_task(
                session.process(ControlFrame("private user", 1, "user_turn_ended"))
            )
        await session.close()
        spans = exporter.get_finished_spans()
        (turn,) = [s for s in spans if s.name == "runtime.turn"]
        assert turn.parent.span_id == parent.get_span_context().span_id
        assert turn.status.status_code == trace.StatusCode.ERROR
        assert sum(1 for s in spans if s.parent and s.parent.span_id == turn.context.span_id) == 2
        assert all("private" not in s.to_json() for s in spans)
        assert not trace.get_current_span().get_span_context().is_valid

    try:
        asyncio.run(scenario())
    finally:
        provider.shutdown()
