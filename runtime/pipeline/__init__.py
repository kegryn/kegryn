"""Voice pipeline composition and per-session context."""

from typing import TYPE_CHECKING

from .context import PipelineContext
from .pipeline import Pipeline

if TYPE_CHECKING:
    from .voice import build_voice_pipeline


def __getattr__(name: str) -> object:
    if name == "build_voice_pipeline":
        from .voice import build_voice_pipeline

        return build_voice_pipeline
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


__all__ = ["Pipeline", "PipelineContext", "build_voice_pipeline"]
