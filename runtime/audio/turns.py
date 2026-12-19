"""Speech onset, interruption and endpoint decisions on the Silero clock."""

from collections.abc import Iterator, Sequence
from dataclasses import dataclass, field

from .vad import VAD_WINDOW_SAMPLES, WINDOW_MS, VADResult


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
class SpeechTurn:
    """One call's onset, endpoint and normalized mono PCM16 history."""

    config: SpeechConfig = field(default_factory=SpeechConfig)
    _candidate_ms: int = 0
    _duration_ms: int = 0
    _silence_ms: int = 0
    _voiced_ms: int = 0
    _pending: bytes = b""
    _history: bytearray = field(default_factory=bytearray)

    @property
    def active(self) -> bool:
        return self._duration_ms > 0

    def advance(self, detection: VADResult, *, playing: bool = False) -> float | None:
        if not self.active:
            self._candidate_ms = self._candidate_ms + WINDOW_MS if detection.is_speech else 0
            required = self.config.min_speech_ms
            if playing:
                required = max(required, self.config.barge_in_ms)
            if self._candidate_ms >= required:
                self._duration_ms = self._voiced_ms = self._candidate_ms
                self._candidate_ms = 0
            return None

        self._duration_ms += WINDOW_MS
        if detection.is_speech:
            self._voiced_ms += WINDOW_MS
            self._silence_ms = 0
            return None

        self._silence_ms += WINDOW_MS
        # Short answers end quickly. Allow one more silent window for each
        # 160 ms of voiced audio, capped to keep the pause budget bounded.
        endpoint = min(
            self.config.max_silence_ms,
            self.config.min_silence_ms + (self._voiced_ms // 160) * WINDOW_MS,
        )
        if self._silence_ms < endpoint:
            return None
        duration = self._duration_ms / 1000
        self._duration_ms = self._silence_ms = self._voiced_ms = 0
        return duration

    def segments(
        self, pcm: bytes, detections: Sequence[VADResult], rate: int, *, playing: bool
    ) -> Iterator[tuple[bytes, bool, float | None]]:
        """Yield ordered audio, onset and optional end duration at window boundaries."""
        width = VAD_WINDOW_SAMPLES[rate] * 2
        data = self._pending + pcm
        complete = len(detections) * width
        if not complete <= len(data) < complete + width:
            raise ValueError("PCM and Silero windows are out of sync")
        self._pending = data[complete:]
        output = bytearray()
        onset = False
        for index, detection in enumerate(detections):
            window = data[index * width : (index + 1) * width]
            was_active = self.active
            duration = self.advance(detection, playing=playing)
            if not was_active:
                self._history.extend(window)
                if not self.active:
                    keep = (self.config.pre_roll_ms + self._candidate_ms) * rate * 2 // 1000
                    del self._history[: max(0, len(self._history) - keep)]
                    continue
                onset = True
                output.extend(self._history)
                self._history.clear()
            else:
                output.extend(window)
            if duration is not None:
                yield bytes(output), onset, duration
                output.clear()
                onset = False
                playing = True
        if output:
            yield bytes(output), onset, None
