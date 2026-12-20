"""Confirm contiguous speech before interrupting an assistant response."""

from dataclasses import dataclass

from ..audio.vad import WINDOW_MS, VADResult
from .detection import SpeechConfig


@dataclass(slots=True)
class SpeechCandidate:
    duration_ms: int = 0
    _overlap: bool = False
    _confidence: float = 0.0

    def advance(self, detection: VADResult, config: SpeechConfig, playing: bool) -> int:
        if not detection.is_speech:
            self._reset()
            return 0

        self.duration_ms += WINDOW_MS
        self._confidence += detection.probability
        # Keep the stricter threshold across short gaps in assistant playback.
        self._overlap |= playing
        required = config.min_speech_ms
        if self._overlap:
            required = max(required, config.barge_in_ms)
            # Give borderline speech more time to distinguish it from short noise.
            if self._confidence * WINDOW_MS < 0.65 * self.duration_ms:
                required += 2 * WINDOW_MS
        if self.duration_ms < required:
            return 0
        duration = self.duration_ms
        self._reset()
        return duration

    def _reset(self) -> None:
        self.duration_ms = 0
        self._overlap = False
        self._confidence = 0.0
