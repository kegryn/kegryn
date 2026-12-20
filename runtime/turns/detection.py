from dataclasses import dataclass

from ..audio.vad import WINDOW_MS


@dataclass(frozen=True, slots=True)
class SpeechConfig:
    """Durations in milliseconds, evaluated on Silero's 32 ms audio clock."""

    min_speech_ms: int = 96
    barge_in_ms: int = 160
    pre_roll_ms: int = 160
    min_silence_ms: int = 320
    max_silence_ms: int = 512

    def __post_init__(self) -> None:
        if not 32 <= self.min_speech_ms <= 512 or not 32 <= self.barge_in_ms <= 512:
            raise ValueError("speech and barge-in durations must be 32–512 ms")
        if not 0 <= self.pre_roll_ms <= 500:
            raise ValueError("pre-roll must be 0–500 ms")
        if not 96 <= self.min_silence_ms <= self.max_silence_ms <= 512:
            raise ValueError("silence durations must satisfy 96 <= minimum <= maximum <= 512 ms")


@dataclass(slots=True)
class EndpointSignal:
    """One utterance's STT hint. Local speech invalidates a previous pause."""

    confirmed: bool = False

    _hesitations: int = 0

    def resume(self, silence_ms: int) -> None:
        self.confirmed = False
        # Ignore tiny gaps between syllables. Repeated pauses suggest the
        # caller needs more time to complete this particular utterance.
        if silence_ms >= 160:
            self._hesitations += 1

    def silence_limit(self, config: SpeechConfig, voiced_ms: int) -> int:
        if self.confirmed:
            return config.min_silence_ms
        windows = voiced_ms // 160 + 2 * max(0, self._hesitations - 1)
        return min(config.max_silence_ms, config.min_silence_ms + windows * WINDOW_MS)
