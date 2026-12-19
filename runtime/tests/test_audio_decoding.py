"""Tests for compressed packet decoding and streaming resampler tails."""

import asyncio

import av
import numpy as np
import pytest
from runtime.audio.codecs import AudioFormat, SampleFormat
from runtime.audio.decoding import AudioDecoder
from runtime.audio.resampling import StreamingResampler
from runtime.audio.streaming import StreamingAudioProcessor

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


def test_pcmu_resampling_overshoot_is_clipped_before_vad() -> None:
    from runtime.audio.codecs import decode_g711

    class PeakVAD(_RecordingVAD):
        async def process(
            self, session_id: str, samples: np.ndarray, sample_rate: int = TARGET_RATE
        ) -> list[object]:
            if len(samples):
                assert np.isfinite(samples).all()
                assert np.abs(samples).max() <= 1
                self.windows.append(int(np.count_nonzero(np.abs(samples) == 1)))
            return []

    async def scenario() -> None:
        vad = PeakVAD()
        processor = StreamingAudioProcessor(
            vad, source_format=AudioFormat(8000), target_sample_rate=16000
        )  # type: ignore[arg-type]
        packet = decode_g711(bytes([255] * 40 + [128] * 40 + [255] * 40 + [0] * 40), 0)
        for _ in range(12):
            await processor.process("call", packet)
        assert sum(vad.windows) > 0
        await processor.close()

    asyncio.run(scenario())


def test_native_input_emits_every_packet_without_filter_delay() -> None:
    async def scenario() -> None:
        vad = _RecordingVAD()
        source = StreamingAudioProcessor(
            vad,  # type: ignore[arg-type]
            source_format=AudioFormat(8000),
            target_sample_rate=8000,
        )
        for _ in range(20):
            result = await source.process("call", bytes(320))
            assert result.pcm == bytes(320)
        assert vad.windows == [160] * 20
        assert await source.flush("call") is None
        await source.close()

    asyncio.run(scenario())


def test_resampling_latency_by_quality() -> None:
    """Benchmark filter buffering in 20 ms input packets, independent of CPU speed."""
    for quality in ("QQ", "LQ", "MQ", "HQ", "VHQ"):
        stream = StreamingResampler(8000, 16000, quality=quality)
        samples = np.zeros(160, dtype=np.float32)
        counts = [len(stream.process(samples)) for _ in range(100)]
        first = next(i for i, count in enumerate(counts) if count)
        print(f"{quality} first output after {first * 20} ms of buffered input")
        assert first <= 5
        assert sum(counts) + len(stream.process(samples[:0], final=True)) == 32000


@pytest.mark.parametrize("rate", [8000, 16000])
def test_native_pcm_is_bit_exact_and_scratch_is_per_call(rate: int) -> None:
    async def scenario() -> None:
        processor = StreamingAudioProcessor(_RecordingVAD(), source_format=AudioFormat(rate))
        packet = np.array([-32768, -1, 0, 32767] * 40, dtype="<i2").tobytes()
        result = await processor.process("a", packet)
        assert result.sample_rate == rate
        assert result.pcm is packet
        scratch = processor._streams["a"].scratch
        await processor.process("a", bytes(len(packet)))
        await processor.process("b", packet)
        assert processor._streams["a"].scratch is scratch
        assert not np.shares_memory(scratch, processor._streams["b"].scratch)
        assert result.pcm == packet
        await processor.close()

    asyncio.run(scenario())


@pytest.mark.parametrize("flush", [False, True])
def test_cancelled_resampler_cannot_touch_next_packet(monkeypatch, flush: bool) -> None:
    import threading

    async def scenario() -> None:
        processor = StreamingAudioProcessor(
            _RecordingVAD(), source_format=AudioFormat(8000), target_sample_rate=16000, quality="QQ"
        )
        packet = np.full(240, 1000, dtype="<i2").tobytes()
        await processor.process("call", packet)
        retired = processor._streams["call"].resampler
        started = asyncio.Event()
        release = threading.Event()
        loop = asyncio.get_running_loop()
        snapshots = []

        def blocked(samples, *, final=False):
            snapshots.append(samples.copy())
            loop.call_soon_threadsafe(started.set)
            release.wait(3)
            snapshots.append(samples.copy())
            return samples

        monkeypatch.setattr(retired, "process", blocked)
        task = asyncio.create_task(
            processor.flush("call") if flush else processor.process("call", packet)
        )
        try:
            await asyncio.wait_for(started.wait(), 1)
            task.cancel()
            with pytest.raises(asyncio.CancelledError):
                await asyncio.wait_for(task, 1)
            assert processor._streams["call"].resampler is not retired
            result = await processor.process("call", bytes(320))
            assert result.pcm and not any(result.pcm)
        finally:
            release.set()
            await processor.close()
        return snapshots

    before, after = asyncio.run(scenario())
    np.testing.assert_array_equal(before, after)
