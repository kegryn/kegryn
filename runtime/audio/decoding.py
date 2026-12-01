"""Stateful decoding of compressed audio packets with PyAV."""

from __future__ import annotations

from collections.abc import Iterable
from dataclasses import dataclass

import av
import numpy as np


@dataclass(frozen=True, slots=True)
class DecodedAudio:
    """A decoded PCM audio frame and its source format."""

    data: bytes
    sample_rate: int
    channels: int


class AudioDecoder:
    """Decode packets for one compressed audio stream.

    Keep one decoder per stream. Packet boundaries and codec state are owned by
    the decoder; resampling remains the responsibility of StreamingResampler.
    """

    def __init__(
        self,
        codec_name: str,
        *,
        max_packet_bytes: int = 1_048_576,
    ) -> None:
        if not codec_name.strip():
            raise ValueError("codec_name must not be empty")
        if max_packet_bytes <= 0:
            raise ValueError("max_packet_bytes must be positive")

        self._codec = av.CodecContext.create(codec_name, "r")
        # Sample rate and channel layout are preserved; this only converts the
        # decoded sample format to interleaved s16. AudioFrame has no reformat().
        self._resampler = av.AudioResampler(format="s16")
        self._max_packet_bytes = max_packet_bytes
        self._closed = False

    def decode(self, packet_data: bytes | None) -> tuple[DecodedAudio, ...]:
        """Decode one complete codec packet, or flush when packet_data is None."""
        if self._closed:
            raise RuntimeError("audio decoder is closed")
        if packet_data is not None:
            if not packet_data:
                raise ValueError("audio packet must not be empty")
            if len(packet_data) > self._max_packet_bytes:
                raise ValueError("audio packet exceeds configured size limit")
            packet = av.Packet(packet_data)
        else:
            packet = None

        decoded = self._convert(self._codec.decode(packet))
        if packet_data is None:
            # Drain any samples the format converter still holds.
            decoded.extend(self._convert(self._resampler.resample(None)))
            self._closed = True
        return tuple(decoded)

    def _convert(self, frames: Iterable[av.AudioFrame]) -> list[DecodedAudio]:
        decoded: list[DecodedAudio] = []
        for frame in frames:
            channels = frame.layout.nb_channels
            if channels not in (1, 2):
                raise ValueError("only mono and stereo decoded audio are supported")
            if frame.sample_rate <= 0:
                raise ValueError("decoded audio has an invalid sample rate")

            for pcm_frame in self._resampler.resample(frame):
                samples = np.asarray(pcm_frame.to_ndarray(), dtype="<i2")
                decoded.append(
                    DecodedAudio(
                        data=samples.reshape(-1).tobytes(),
                        sample_rate=pcm_frame.sample_rate,
                        channels=pcm_frame.layout.nb_channels,
                    )
                )
        return decoded

    def close(self) -> None:
        """Release codec state and prevent further packet decoding."""
        self._closed = True
