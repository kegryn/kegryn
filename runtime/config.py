"""Voice worker settings read once before loading native models."""

from collections.abc import Mapping
from dataclasses import dataclass, field
from os import environ
from pathlib import Path
from typing import Self

from .audio.codecs import TELEPHONY_RATE
from .audio.resampling import SOXR_QUALITIES
from .audio.vad import VAD_WINDOW_SAMPLES
from .sessions.capacity import cpu_budget
from .turns.detection import SpeechConfig


def _privacy_concurrency() -> int:
    # Each analyzer loads its own NLP model. Only allocate a second copy
    # with at least two CPUs and 1 GiB of memory available to the worker.
    if cpu_budget() < 2:
        return 1
    try:
        limit = Path("/sys/fs/cgroup/memory.max").read_text().strip()
        if limit != "max" and int(limit) < 1 << 30:
            return 1
        with Path("/proc/meminfo").open() as info:
            return 2 if int(info.readline().split()[1]) >= 1 << 20 else 1
    except (OSError, ValueError, IndexError):
        return 1


@dataclass(frozen=True)
class WorkerConfig:
    model_path: str = "/run/models/silero.onnx"
    input_rate: int = TELEPHONY_RATE
    soxr_quality: str = "QQ"
    vad_threshold: float = 0.5
    vad_concurrency: int = field(default_factory=lambda: max(1, min(4, int(cpu_budget()))))
    speech: SpeechConfig = SpeechConfig()
    privacy_concurrency: int = field(default_factory=_privacy_concurrency)
    privacy_timeout_ms: int = 500
    max_sessions: int = 32

    def __post_init__(self) -> None:
        if not self.model_path.strip():
            raise ValueError("model_path is required")
        if self.input_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("input_rate must be 8000 or 16000")
        if self.soxr_quality not in SOXR_QUALITIES:
            raise ValueError("invalid soxr_quality")
        if not 0 < self.vad_threshold < 1:
            raise ValueError("vad_threshold must be between 0 and 1")
        if not 1 <= self.vad_concurrency <= 64:
            raise ValueError("vad_concurrency must be between 1 and 64")
        if not 1 <= self.privacy_concurrency <= 8:
            raise ValueError("privacy_concurrency must be between 1 and 8")
        if not 1 <= self.privacy_timeout_ms <= 10000:
            raise ValueError("privacy_timeout_ms must be between 1 and 10000")
        if not 1 <= self.max_sessions <= 0xFFFFFFFF:
            raise ValueError("RUNTIME_MAX_SESSIONS must be a positive uint32")

    @classmethod
    def from_env(cls, env: Mapping[str, str] = environ, *, model_path: str | None = None) -> Self:
        try:
            sessions = int(env.get("RUNTIME_MAX_SESSIONS", str(cls.max_sessions)))
        except ValueError:
            raise ValueError("RUNTIME_MAX_SESSIONS must be an integer") from None
        return cls(
            max_sessions=sessions, model_path=cls.model_path if model_path is None else model_path
        )
