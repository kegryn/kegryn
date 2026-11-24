"""LLM-stage processor contract."""
from __future__ import annotations

from abc import abstractmethod
from typing import TYPE_CHECKING
from collections.abc import Sequence

from ..frames.base import Frame
from ..frames.text import TextFrame
if TYPE_CHECKING:
    from ..pipeline.context import PipelineContext
from .base import Processor


class LLMProcessor(Processor):
    """Handles text input for an LLM stage without owning provider clients."""

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        if not isinstance(frame, TextFrame):
            return (frame,)
        return await self.process_prompt(frame, context)

    @abstractmethod
    async def process_prompt(
        self,
        frame: TextFrame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        """Process an LLM prompt and emit runtime frames."""
