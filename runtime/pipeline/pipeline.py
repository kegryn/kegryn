"""Sequential asynchronous frame-processing pipeline with stage telemetry."""

from __future__ import annotations

import asyncio
from collections.abc import Sequence
from contextlib import AbstractContextManager, nullcontext
from functools import partial
from time import monotonic

from ..frames.base import Frame
from ..privacy.processor import PIIAnonymizationProcessor
from ..processors.llm import LLMGenerationProcessor
from ..processors.output import AudioOutputProcessor
from ..processors.stt import STTProcessor
from ..processors.tools import ToolAuthorizer, ToolGateway, ToolInvocationProcessor
from ..processors.tts import TTSProcessor
from ..providers.contracts import (
    AudioOutput,
    LanguageModel,
    SpeechSynthesizer,
    StreamingSpeechRecognizer,
)
from ..telemetry.metrics import MetricRegistry
from ..telemetry.tracing import PipelineTracer, Span, Tracer
from .context import PipelineContext
from .processor import Processor


class Pipeline:
    """Run frames through ordered stages and manage processor resources."""

    def __init__(
        self,
        processors: Sequence[Processor],
        *,
        metrics: MetricRegistry | None = None,
        tracer: Tracer | PipelineTracer | None = None,
    ) -> None:
        self._processors = tuple(processors)
        self._metrics = metrics
        self._tracer = tracer
        self._closed = False

    def configure_telemetry(
        self,
        metrics: MetricRegistry,
        tracer: Tracer | PipelineTracer,
    ) -> None:
        """Attach the runtime's shared telemetry instruments before startup."""
        if self._closed:
            raise RuntimeError("pipeline is closed")
        self._metrics = metrics
        self._tracer = tracer

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> tuple[Frame, ...]:
        """Run a frame through each stage, preserving emission order."""
        if self._closed:
            raise RuntimeError("pipeline is closed")
        return await self._process_from(frame, context, 0)

    async def _process_from(
        self,
        frame: Frame,
        context: PipelineContext,
        start_index: int,
    ) -> tuple[Frame, ...]:
        if frame.session_id != context.session_id:
            raise ValueError("frame and pipeline context session IDs do not match")
        previous = context.emit

        frames: tuple[Frame, ...] = (frame,)
        try:
            for index in range(start_index, len(self._processors)):
                processor = self._processors[index]
                processor_name = type(processor).__name__
                context.emit = partial(self._process_from, context=context, start_index=index + 1)
                emitted: list[Frame] = []
                for current in frames:
                    started_at = monotonic()
                    try:
                        with self._span(processor_name, current):
                            results = await processor.process(current, context)
                            for result in results:
                                if result.session_id != context.session_id:
                                    raise ValueError(
                                        "processor emitted a frame for a different session"
                                    )
                                emitted.append(result)
                    except asyncio.CancelledError:
                        self._observe_stage(processor_name, "cancelled", monotonic() - started_at)
                        raise
                    except Exception:
                        self._observe_stage(processor_name, "error", monotonic() - started_at)
                        raise
                    self._observe_stage(processor_name, "success", monotonic() - started_at)
                frames = tuple(emitted)
                if not frames:
                    break
            return frames
        finally:
            context.emit = previous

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
        if self._closed:
            return
        self._closed = True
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
    privacy_processor: PIIAnonymizationProcessor | None = None,
    tool_authorizer: ToolAuthorizer | None = None,
    tool_gateway: ToolGateway | None = None,
) -> Pipeline:
    """Compose STT → optional privacy → LLM → optional tools → TTS → output."""
    if (tool_authorizer is None) != (tool_gateway is None):
        raise ValueError("tool_authorizer and tool_gateway must be configured together")

    tools = (
        ToolInvocationProcessor(tool_authorizer, tool_gateway, privacy=privacy_processor)
        if tool_authorizer is not None and tool_gateway is not None
        else None
    )
    stages: tuple[Processor | None, ...] = (
        STTProcessor(recognizer),
        privacy_processor,
        LLMGenerationProcessor(model, privacy=privacy_processor),
        tools,
        TTSProcessor(synthesizer),
        AudioOutputProcessor(output),
    )
    return Pipeline(tuple(stage for stage in stages if stage is not None))
