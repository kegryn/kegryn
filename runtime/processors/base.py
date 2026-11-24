"""Base contract for runtime frame processors."""
from __future__ import annotations

from abc import ABC, abstractmethod
from typing import TYPE_CHECKING
from collections.abc import Sequence

from ..frames.base import Frame
if TYPE_CHECKING:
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
