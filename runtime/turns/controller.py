from collections.abc import Iterator, Sequence
from dataclasses import dataclass, field

from ..audio.vad import VAD_WINDOW_SAMPLES, WINDOW_MS, VADResult
from .detection import EndpointSignal, SpeechConfig
from .idle import ConversationIdle
from .interruption import SpeechCandidate


@dataclass(slots=True)
class TurnController:
    """One call's onset, endpoint and normalized mono PCM16 history."""

    config: SpeechConfig = field(default_factory=SpeechConfig)
    idle: ConversationIdle = field(default_factory=ConversationIdle)
    endpoint: EndpointSignal = field(default_factory=EndpointSignal)
    trailing_silence: float = 0.0
    endpoint_at: float | None = None
    end_reason: str = "silence"
    _candidate: SpeechCandidate = field(default_factory=SpeechCandidate)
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
            duration = self._candidate.advance(detection, self.config, playing)
            if duration:
                self.endpoint = EndpointSignal()
                self._duration_ms = self._voiced_ms = duration
            return None

        self._duration_ms += WINDOW_MS
        if detection.is_speech:
            self.endpoint.resume(self._silence_ms)
            self._voiced_ms += WINDOW_MS
            self._silence_ms = 0
            return None

        self._silence_ms += WINDOW_MS
        if self._silence_ms < self.endpoint.silence_limit(self.config, self._voiced_ms):
            return None
        self.end_reason = "stt_endpoint" if self.endpoint.confirmed else "silence"
        self.trailing_silence = self._silence_ms / 1000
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
                    keep = (
                        (self.config.pre_roll_ms + self._candidate.duration_ms) * rate * 2 // 1000
                    )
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
