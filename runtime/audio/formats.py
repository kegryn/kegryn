"""Canonical audio formats used at runtime boundaries."""

from dataclasses import dataclass
from enum import StrEnum


class SampleFormat(StrEnum):
    """Supported PCM sample encodings."""

    PCM_S16LE = "pcm_s16le"
    PCM_F32LE = "pcm_f32le"


@dataclass(frozen=True, slots=True)
class AudioFormat:
    """Interleaved PCM audio format."""

    sample_rate: int
    channels: int = 1
    sample_format: SampleFormat = SampleFormat.PCM_S16LE

    def __post_init__(self) -> None:
        if self.sample_rate <= 0:
            raise ValueError("sample_rate must be positive")
        if self.channels not in (1, 2):
            raise ValueError("only mono and stereo PCM are supported")

    @property
    def bytes_per_sample(self) -> int:
        return 2 if self.sample_format is SampleFormat.PCM_S16LE else 4

    @property
    def bytes_per_frame(self) -> int:
        return self.bytes_per_sample * self.channels
