"""Voice worker settings read once before loading native models."""

from collections.abc import Mapping
from dataclasses import dataclass
from os import environ
from typing import Self

from .audio.codecs import TELEPHONY_RATE
from .audio.resampling import SOXR_QUALITIES
from .audio.turns import SpeechConfig
from .audio.vad import VAD_WINDOW_SAMPLES


@dataclass(frozen=True)
class WorkerConfig:
    model_path: str
    input_rate: int = TELEPHONY_RATE
    soxr_quality: str = "QQ"
    vad_threshold: float = 0.5
    vad_concurrency: int = 4
    speech: SpeechConfig = SpeechConfig()
    privacy_concurrency: int = 2
    privacy_timeout_ms: int = 500
    max_sessions: int = 32

    def __post_init__(self) -> None:
        if not self.model_path.strip():
            raise ValueError("SILERO_VAD_MODEL is required")
        if self.input_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("RUNTIME_INPUT_RATE must be 8000 or 16000")
        if self.soxr_quality not in SOXR_QUALITIES:
            raise ValueError("invalid RUNTIME_SOXR_QUALITY")
        if not 0 < self.vad_threshold < 1:
            raise ValueError("RUNTIME_VAD_THRESHOLD must be between 0 and 1")
        if not 1 <= self.vad_concurrency <= 64:
            raise ValueError("RUNTIME_VAD_CONCURRENCY must be between 1 and 64")
        if not 1 <= self.privacy_concurrency <= 8:
            raise ValueError("RUNTIME_PRIVACY_CONCURRENCY must be between 1 and 8")
        if not 1 <= self.privacy_timeout_ms <= 10000:
            raise ValueError("RUNTIME_PRIVACY_TIMEOUT_MS must be between 1 and 10000")
        if not 1 <= self.max_sessions <= 0xFFFFFFFF:
            raise ValueError("RUNTIME_MAX_SESSIONS must be a positive uint32")

    @classmethod
    def from_env(cls, env: Mapping[str, str] = environ) -> Self:
        def integer(name: str, default: int) -> int:
            try:
                return int(env.get(name, str(default)))
            except ValueError:
                raise ValueError(f"{name} must be an integer") from None

        try:
            threshold = float(env.get("RUNTIME_VAD_THRESHOLD", str(cls.vad_threshold)))
        except ValueError:
            raise ValueError("RUNTIME_VAD_THRESHOLD must be numeric") from None

        speech = cls.speech
        return cls(
            model_path=env.get("SILERO_VAD_MODEL", ""),
            input_rate=integer("RUNTIME_INPUT_RATE", cls.input_rate),
            soxr_quality=env.get("RUNTIME_SOXR_QUALITY", cls.soxr_quality).strip().upper(),
            vad_threshold=threshold,
            vad_concurrency=integer("RUNTIME_VAD_CONCURRENCY", cls.vad_concurrency),
            speech=SpeechConfig(
                min_speech_ms=integer("RUNTIME_VAD_MIN_SPEECH_MS", speech.min_speech_ms),
                barge_in_ms=integer("RUNTIME_VAD_BARGE_IN_MS", speech.barge_in_ms),
                pre_roll_ms=integer("RUNTIME_VAD_PRE_ROLL_MS", speech.pre_roll_ms),
                min_silence_ms=integer("RUNTIME_VAD_MIN_SILENCE_MS", speech.min_silence_ms),
                max_silence_ms=integer("RUNTIME_VAD_MAX_SILENCE_MS", speech.max_silence_ms),
            ),
            privacy_concurrency=integer("RUNTIME_PRIVACY_CONCURRENCY", cls.privacy_concurrency),
            privacy_timeout_ms=integer("RUNTIME_PRIVACY_TIMEOUT_MS", cls.privacy_timeout_ms),
            max_sessions=integer("RUNTIME_MAX_SESSIONS", cls.max_sessions),
        )
