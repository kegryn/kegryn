"""Base contract for runtime frame processors."""

from __future__ import annotations

from abc import ABC, abstractmethod
from collections.abc import Sequence
from typing import TYPE_CHECKING

from ..frames.base import Frame

if TYPE_CHECKING:
    from ..pipeline.context import PipelineContext


class Processor(ABC):
    """Transforms frames and owns optional per-session resources."""

    @abstractmethod
    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> Sequence[Frame]:
        """Process a frame and return the frames emitted by this stage."""

    async def on_session_end(self, session_id: str) -> None:
        """Release resources associated with a session."""

    async def close(self) -> None:
        """Release resources owned by this processor."""
