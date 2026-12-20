"""Require sustained speech before interrupting a playing response."""

from .detection import SpeechConfig


def onset_threshold(config: SpeechConfig, *, playing: bool) -> int:
    if playing:
        return max(config.min_speech_ms, config.barge_in_ms)
    return config.min_speech_ms
