"""Text-frame processor contract."""

from __future__ import annotations

from abc import abstractmethod
from typing import TYPE_CHECKING
from collections.abc import Sequence

from ..frames.base import Frame
from ..frames.text import TextFrame

if TYPE_CHECKING:
    from ..pipeline.context import PipelineContext
from .base import Processor


class TextProcessor(Processor):
    """Processes text frames while passing other frame types through."""

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        if not isinstance(frame, TextFrame):
            return (frame,)
        return await self.process_text(frame, context)

    @abstractmethod
    async def process_text(
        self,
        frame: TextFrame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        """Process a text frame."""
