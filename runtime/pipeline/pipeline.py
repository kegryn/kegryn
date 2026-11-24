"""Sequential asynchronous frame-processing pipeline."""

from collections.abc import Sequence

from ..frames.base import Frame
from ..processors.base import Processor
from .context import PipelineContext


class Pipeline:
    """Runs frames through processors in configured order."""

    def __init__(self, processors: Sequence[Processor]) -> None:
        self._processors = tuple(processors)

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> tuple[Frame, ...]:
        """Run a frame through each processor, preserving emission order."""
        if frame.session_id != context.session_id:
            raise ValueError("frame and pipeline context session IDs do not match")

        frames: tuple[Frame, ...] = (frame,)
        for processor in self._processors:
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
