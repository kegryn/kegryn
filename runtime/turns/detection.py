from dataclasses import dataclass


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
