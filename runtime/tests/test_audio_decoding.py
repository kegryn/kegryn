"""Tests for compressed packet decoding and streaming resampler tails."""

import asyncio

import av
import numpy as np
import pytest
from runtime.audio.decoding import AudioDecoder
from runtime.audio.formats import AudioFormat, SampleFormat
from runtime.audio.resampling import StreamingResampler
from runtime.audio.streaming import AudioChunkResult, StreamingAudioProcessor
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.control import ControlFrame
from runtime.pipeline.context import PipelineContext
from runtime.processors.speech.vad import VADProcessor

SOURCE_RATE = 48000
TARGET_RATE = 16000


def _opus_packets(samples: int = 960) -> list[bytes]:
    """Encode real Opus packets so decoding exercises a genuine codec payload."""
    encoder = av.CodecContext.create("libopus", "w")
    encoder.sample_rate = SOURCE_RATE
    encoder.format = "s16"
    encoder.layout = "mono"
    encoder.bit_rate = 24000
    encoder.open()
    tone = np.sin(2 * np.pi * 440 * np.arange(samples) / SOURCE_RATE) * 8000
    pcm = tone.astype("<i2").reshape(1, -1)
    frame = av.AudioFrame.from_ndarray(pcm, format="s16", layout="mono")
    frame.sample_rate = SOURCE_RATE
    return [bytes(packet) for packet in encoder.encode(frame)]


def _reference_decode(packet: bytes) -> list[av.AudioFrame]:
    """Decode a packet with a bare PyAV context to get independent sample counts."""
    return av.CodecContext.create("libopus", "r").decode(av.Packet(packet))


def test_decoder_decodes_real_codec_packet_to_interleaved_s16() -> None:
    packets = _opus_packets()
    assert packets, "opus encoder produced no packets"

    decoder = AudioDecoder("libopus")
    decoded = decoder.decode(packets[0])

    assert len(decoded) == 1
    audio = decoded[0]
    assert audio.sample_rate == SOURCE_RATE
    assert audio.channels == _reference_decode(packets[0])[0].layout.nb_channels

    expected_samples = sum(frame.samples for frame in _reference_decode(packets[0]))
    samples = np.frombuffer(audio.data, dtype="<i2")
    assert samples.size == expected_samples * audio.channels
    assert len(audio.data) == expected_samples * audio.channels * 2
    assert np.abs(samples).max() > 0


def test_decoder_accumulates_a_full_stream_of_real_packets() -> None:
    packets = _opus_packets()
    assert packets

    decoder = AudioDecoder("libopus")
    decoded = [item for packet in packets for item in decoder.decode(packet)]
    assert decoded

    reference = [frame for packet in packets for frame in _reference_decode(packet)]
    expected_samples = sum(frame.samples for frame in reference)
    assert {item.sample_rate for item in decoded} == {SOURCE_RATE}
    assert {item.channels for item in decoded} == {reference[0].layout.nb_channels}
    assert sum(len(item.data) for item in decoded) == (
        expected_samples * reference[0].layout.nb_channels * 2
    )


def test_decoder_flush_closes_the_stream() -> None:
    decoder = AudioDecoder("libopus")
    decoder.decode(_opus_packets()[0])

    assert decoder.decode(None) == ()
    with pytest.raises(RuntimeError, match="closed"):
        decoder.decode(_opus_packets()[0])


def test_streaming_resampler_flush_conserves_samples() -> None:
    frames = SOURCE_RATE
    audio = np.zeros((frames, 1), dtype=np.float32)

    unflushed = StreamingResampler(SOURCE_RATE, TARGET_RATE)
    emitted = sum(
        len(unflushed.process(audio[start : start + 4096])) for start in range(0, frames, 4096)
    )
    assert emitted < TARGET_RATE

    flushed = StreamingResampler(SOURCE_RATE, TARGET_RATE)
    emitted = sum(
        len(flushed.process(audio[start : start + 4096])) for start in range(0, frames, 4096)
    )
    tail = flushed.process(np.zeros((0, 1), dtype=np.float32), final=True)

    assert len(tail) > 0
    assert emitted + len(tail) == TARGET_RATE


class _RecordingVAD:
    def __init__(self) -> None:
        self.windows: list[int] = []

    async def process(
        self, session_id: str, samples: np.ndarray, sample_rate: int = TARGET_RATE
    ) -> list[object]:
        self.windows.append(int(np.asarray(samples).size))
        return []

    async def reset(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        return None


class _StubAudio:
    """Scripted streaming processor exposing the same surface as the real one."""

    source_format = AudioFormat(TARGET_RATE, 1, SampleFormat.PCM_S16LE)

    def __init__(self, batches: list[tuple[VADResult, ...]]) -> None:
        self._batches = batches
        self.flushes = 0

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        batch = self._batches.pop(0) if self._batches else ()
        return AudioChunkResult(pcm=data, sample_rate=TARGET_RATE, channels=1, vad=batch)

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        self.flushes += 1
        return AudioChunkResult(pcm=b"turn-tail", sample_rate=TARGET_RATE, channels=1, vad=())

    async def remove_session(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        return None


def test_vad_processor_flushes_the_tail_when_a_turn_ends() -> None:
    async def scenario() -> None:
        silence = tuple(VADResult(0.0, False) for _ in range(20))
        audio = _StubAudio([(VADResult(0.9, True),), silence])
        processor = VADProcessor(audio)  # type: ignore[arg-type]
        context = PipelineContext(session_id="call-turn-tail", agent_id="agent-tail")

        def frame(sequence: int) -> AudioFrame:
            return AudioFrame(
                session_id="call-turn-tail",
                sequence=sequence,
                data=b"chunk",
                sample_rate=TARGET_RATE,
                channels=1,
            )

        started = await processor.process(frame(1), context)
        assert [item.action for item in started if isinstance(item, ControlFrame)] == [
            "user_turn_started"
        ]
        assert audio.flushes == 0

        ended = await processor.process(frame(2), context)
        audio_frames = [item for item in ended if isinstance(item, AudioFrame)]
        controls = [item for item in ended if isinstance(item, ControlFrame)]
        assert [item.data for item in audio_frames] == [b"chunk", b"turn-tail"]
        assert [item.action for item in controls] == ["user_turn_ended"]
        assert ended[-1] is controls[0]
        assert audio.flushes == 1

    asyncio.run(scenario())


def test_streaming_processor_flush_emits_the_turn_tail() -> None:
    async def scenario() -> None:
        vad = _RecordingVAD()
        processor = StreamingAudioProcessor(
            vad,  # type: ignore[arg-type]
            source_format=AudioFormat(SOURCE_RATE, 2, SampleFormat.PCM_S16LE),
        )
        pcm = np.zeros((SOURCE_RATE, 2), dtype="<i2").tobytes()
        chunk_bytes = 4096 * 4

        emitted = 0
        for start in range(0, len(pcm), chunk_bytes):
            result = await processor.process("call-tail", pcm[start : start + chunk_bytes])
            emitted += len(result.pcm) // 2
        assert emitted < TARGET_RATE

        tail = await processor.flush("call-tail")
        assert tail is not None
        assert tail.sample_rate == TARGET_RATE
        assert tail.channels == 1
        assert emitted + len(tail.pcm) // 2 == TARGET_RATE
        assert await processor.flush("call-tail") is None

        await processor.close()

    asyncio.run(scenario())
