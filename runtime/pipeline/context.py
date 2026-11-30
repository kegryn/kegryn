"""Per-session context shared by pipeline processors."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from ..frames.base import Frame
    from ..telemetry.metrics import MetricRegistry

FrameEmitter = Callable[["Frame", int], Awaitable[tuple["Frame", ...]]]


@dataclass(slots=True)
class PipelineContext:
    """Mutable state scoped to one pipeline session."""

    session_id: str
    agent_id: str
    metadata: dict[str, object] = field(default_factory=dict)
    metrics: MetricRegistry | None = field(default=None, repr=False)
    emit_from: FrameEmitter | None = field(default=None, repr=False)
    processor_index: int = field(default=-1, repr=False)
