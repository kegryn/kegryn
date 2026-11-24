"""Base contract for runtime frame processors."""

from abc import ABC, abstractmethod
from collections.abc import Sequence

from ..frames.base import Frame
from ..pipeline.context import PipelineContext


class Processor(ABC):
    """Transforms one frame into zero or more frames."""

    @abstractmethod
    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        """Process a frame and return the frames emitted by this stage."""
