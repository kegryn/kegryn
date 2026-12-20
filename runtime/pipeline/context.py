from __future__ import annotations

from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from typing import TYPE_CHECKING

from ..context.aggregation import SpeechProgress
from ..context.history import History
from ..frames.base import Frame
from ..telemetry.usage import ProviderUsage

if TYPE_CHECKING:
    from ..telemetry.metrics import MetricRegistry
    from ..transports.output import AudioPlayback
    from ..turns.controller import TurnController

FrameEmitter = Callable[["Frame"], Awaitable[tuple["Frame", ...]]]


@dataclass(slots=True)
class PipelineContext:
    """Mutable state scoped to one pipeline session."""

    session_id: str
    agent_id: str
    metadata: dict[str, object] = field(default_factory=dict)
    metrics: MetricRegistry | None = field(default=None, repr=False)
    history: History = field(default_factory=list, repr=False)
    emit: FrameEmitter | None = field(default=None, repr=False)
    speech: SpeechProgress = field(default_factory=SpeechProgress, repr=False)
    playback: AudioPlayback | None = field(default=None, repr=False)
    usage: dict[str, ProviderUsage] = field(default_factory=dict, repr=False)
    tool_keys: set[tuple[str, str]] = field(default_factory=set, repr=False)
    turns: TurnController | None = field(default=None, repr=False)
