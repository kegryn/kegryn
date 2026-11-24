"""Vendor-specific integrations for the Kegryn voice runtime."""

from .events import TextDelta, TranscriptEvent

__all__ = ["TextDelta", "TranscriptEvent"]
