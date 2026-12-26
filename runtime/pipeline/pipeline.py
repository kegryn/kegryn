"""Sequential asynchronous frame-processing pipeline with stage telemetry."""

from __future__ import annotations

import asyncio
from collections.abc import Sequence
from contextlib import AbstractContextManager, nullcontext
from dataclasses import replace
from time import monotonic

from ..execution.deadlines import Circuit
from ..frames.base import Frame
from ..privacy.processor import PrivacyProcessor
from ..processors.llm import LLMGenerationProcessor
from ..processors.output import AudioOutputProcessor
from ..processors.stt import STTProcessor
from ..processors.tools import (
    KnowledgeSearcher,
    ToolAuthorizer,
    ToolGateway,
    ToolInvocationProcessor,
)
from ..processors.tts import TTSProcessor
from ..providers.contracts import (
    AudioOutput,
    LanguageModel,
    SpeechSynthesizer,
    StreamingSpeechRecognizer,
)
from ..telemetry.metrics import MetricRegistry
from ..telemetry.tracing import PipelineTracer, Span, Tracer
from ..telemetry.usage import ProviderUsage
from .context import PipelineContext
from .processor import Processor


class Pipeline:
    """Run frames through ordered stages and manage processor resources."""

    MAX_STAGE_BATCH = 64

    def __init__(
        self,
        processors: Sequence[Processor],
        *,
        metrics: MetricRegistry | None = None,
        tracer: Tracer | PipelineTracer | None = None,
    ) -> None:
        self.usage: dict[str, ProviderUsage] = {}
        self._processors = tuple(processors)
        self._metrics = metrics
        self._tracer = tracer
        self._closing: asyncio.Task[None] | None = None
        self._warming: list[asyncio.Task[None]] = []
        self._running = 0
        self._idle = asyncio.Event()
        self._idle.set()

    def prewarm(self, provider: object, circuit: Circuit) -> None:
        warm = getattr(provider, "prewarm", None)
        if warm is None or circuit.until:
            return

        async def connect() -> None:
            try:
                async with asyncio.timeout(2):
                    await warm()
            except Exception:
                # Speculative connection setup must never block a real request.
                return

        self._warming.append(asyncio.create_task(connect(), name="provider-prewarm"))

    def configure_telemetry(
        self,
        metrics: MetricRegistry,
        tracer: Tracer | PipelineTracer,
    ) -> None:
        """Attach the runtime's shared telemetry instruments before startup."""
        if self._closing is not None:
            raise RuntimeError("pipeline is closed")
        self._metrics = metrics
        self._tracer = tracer

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> tuple[Frame, ...]:
        """Run a frame through each stage, preserving emission order."""
        if self._closing is not None:
            raise RuntimeError("pipeline is closed")
        self._running += 1
        self._idle.clear()
        try:
            return await self._process_from(frame, context, 0)
        finally:
            self._running -= 1
            if not self._running:
                self._idle.set()

    async def _process_from(
        self,
        frame: Frame,
        context: PipelineContext,
        start_index: int,
    ) -> tuple[Frame, ...]:
        if frame.session_id != context.session_id:
            raise ValueError("frame and pipeline context session IDs do not match")
        frames: tuple[Frame, ...] = (frame,)
        for index in range(start_index, len(self._processors)):
            emitted: list[Frame] = []
            for current in frames:
                await self._run_stage(index, current, context, emitted)
            if not emitted:
                return ()
            frames = tuple(emitted)
        return frames

    async def _run_stage(
        self, index: int, frame: Frame, context: PipelineContext, emitted: list[Frame]
    ) -> None:
        processor = self._processors[index]
        name = type(processor).__name__
        started = monotonic()
        owner = asyncio.current_task()
        active = True

        async def emit(item: Frame) -> tuple[Frame, ...]:
            # Stream directly into downstream stages. Awaiting the result keeps
            # provider reads paced by synthesis, tool completion and playout.
            if not active or asyncio.current_task() is not owner:
                raise RuntimeError("frame emitter used outside its processor invocation")
            if owner is not None and owner.cancelling():
                raise asyncio.CancelledError
            return await self._process_from(item, context, index + 1)

        outcome = "success"
        try:
            with self._span(name, frame):
                # Only the callback is local. History, metadata and metrics stay shared.
                results = await processor.process(
                    frame, replace(context, emit=emit, usage=self.usage)
                )
                if owner is not None and owner.cancelling():
                    raise asyncio.CancelledError
                for result in results:
                    if result.session_id != context.session_id:
                        raise ValueError("processor emitted a frame for a different session")
                    if len(emitted) >= self.MAX_STAGE_BATCH:
                        raise BufferError("stage output batch full, stream frames with emit")
                    emitted.append(result)
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            active = False
            self._observe_stage(name, outcome, monotonic() - started)

    def turn_span(self, sequence: int):
        if self._tracer is None:
            return nullcontext()
        return self._tracer.start_span("runtime.turn", {"turn.sequence": str(sequence)})

    def _span(
        self,
        processor_name: str,
        frame: Frame,
    ) -> AbstractContextManager[object] | Span:
        if self._tracer is None:
            return nullcontext()
        return self._tracer.start_span(
            "runtime.processor",
            {
                "processor": processor_name,
                "frame_type": type(frame).__name__,
            },
        )

    def _observe_stage(
        self,
        processor_name: str,
        outcome: str,
        duration: float,
    ) -> None:
        if self._metrics is None:
            return
        labels = {"processor": processor_name, "outcome": outcome}
        self._metrics.counter("runtime_processor_operations_total", labels).increment()
        self._metrics.histogram(
            "runtime_processor_duration_seconds",
            {"processor": processor_name},
        ).observe(duration)

    async def on_session_end(self, session_id: str) -> None:
        """Notify every stage so it can discard session-scoped buffers."""
        failures: list[BaseException] = []
        for processor in self._processors:
            try:
                await processor.on_session_end(session_id)
            except BaseException as error:
                failures.append(error)
        if failures:
            raise BaseExceptionGroup("pipeline session cleanup failed", failures)

    async def close(self) -> None:
        """Close producers before downstream stages, attempting every cleanup."""
        if self._closing is None:
            self._closing = asyncio.create_task(self._finish_close(), name="pipeline-close")
        await asyncio.shield(self._closing)

    async def _finish_close(self) -> None:
        # Sessions own cancellation. Shared processors outlive every active call.
        for task in self._warming:
            task.cancel()
        await asyncio.gather(*self._warming, return_exceptions=True)
        self._warming.clear()
        await self._idle.wait()
        failures: list[BaseException] = []
        for processor in self._processors:
            try:
                await processor.close()
            except BaseException as error:
                failures.append(error)
        if failures:
            raise BaseExceptionGroup("pipeline processor cleanup failed", failures)


def build_voice_pipeline(
    recognizer: StreamingSpeechRecognizer,
    model: LanguageModel,
    synthesizer: SpeechSynthesizer,
    output: AudioOutput,
    *,
    circuits: tuple[Circuit, Circuit, Circuit] | None = None,
    privacy_processor: PrivacyProcessor | None = None,
    tool_authorizer: ToolAuthorizer | None = None,
    tool_gateway: ToolGateway | None = None,
    knowledge_searcher: KnowledgeSearcher | None = None,
) -> Pipeline:
    """Compose STT → optional privacy → LLM → optional tools → TTS → output."""
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    tools = (
        ToolInvocationProcessor(
            tool_authorizer,
            tool_gateway,
            privacy=privacy_processor,
            knowledge_searcher=knowledge_searcher,
        )
        if tool_authorizer is not None and tool_gateway is not None
        else None
    )
    stt, llm, tts = circuits or (Circuit(), Circuit(), Circuit())
    stages: tuple[Processor | None, ...] = (
        STTProcessor(recognizer, circuit=stt),
        privacy_processor,
        LLMGenerationProcessor(model, circuit=llm, privacy=privacy_processor),
        tools,
        TTSProcessor(synthesizer, circuit=tts),
        AudioOutputProcessor(output),
    )
    return Pipeline(tuple(stage for stage in stages if stage is not None))
