"""Audio-frame processor contract."""

from __future__ import annotations

from abc import abstractmethod
from collections.abc import Sequence
from typing import TYPE_CHECKING

from ...frames.audio import AudioFrame
from ...frames.base import Frame

if TYPE_CHECKING:
    from ...pipeline.context import PipelineContext
from ..base import Processor


class AudioProcessor(Processor):
    """Processes audio frames while passing other frame types through."""

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        if not isinstance(frame, AudioFrame):
            return (frame,)
        return await self.process_audio(frame, context)

    @abstractmethod
    async def process_audio(
        self,
        frame: AudioFrame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        """Process an audio frame."""
