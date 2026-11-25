"""Sequential asynchronous frame-processing pipeline."""

from collections.abc import Sequence

from ..frames.base import Frame
from ..processors.base import Processor
from ..processors.contracts import AudioOutput
from ..processors.output import AudioOutputProcessor
from .context import PipelineContext


class Pipeline:
    """Runs frames through configured stages and manages processor resources."""

    def __init__(self, processors: Sequence[Processor]) -> None:
        self._processors = tuple(processors)
        self._closed = False

    def set_audio_output(self, output: AudioOutput) -> None:
        """Configure the pipeline's transport output before processing."""
        outputs = [
            processor
            for processor in self._processors
            if isinstance(processor, AudioOutputProcessor)
        ]
        if not outputs:
            raise ValueError("pipeline does not contain an audio output processor")
        for processor in outputs:
            processor.set_output(output)

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> tuple[Frame, ...]:
        """Run a frame through each stage, preserving emission order."""
        if self._closed:
            raise RuntimeError("pipeline is closed")
        context.emit_from = lambda emitted, start: self._process_from(
            emitted, context, start
        )
        return await self._process_from(frame, context, 0)

    async def _process_from(
        self,
        frame: Frame,
        context: PipelineContext,
        start_index: int,
    ) -> tuple[Frame, ...]:
        if frame.session_id != context.session_id:
            raise ValueError("frame and pipeline context session IDs do not match")
        if start_index < 0 or start_index > len(self._processors):
            raise ValueError("pipeline start index is out of range")

        frames: tuple[Frame, ...] = (frame,)
        try:
            for index in range(start_index, len(self._processors)):
                processor = self._processors[index]
                context.processor_index = index
                emitted: list[Frame] = []
                for current in frames:
                    results = await processor.process(current, context)
                    for result in results:
                        if result.session_id != context.session_id:
                            raise ValueError(
                                "processor emitted a frame for a different session"
                            )
                        emitted.append(result)
                frames = tuple(emitted)
                if not frames:
                    break
            return frames
        finally:
            context.processor_index = -1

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
