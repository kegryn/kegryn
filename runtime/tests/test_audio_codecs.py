"""Tests for the PCM codec boundary."""

import numpy as np
import pytest

from runtime.audio.codecs import decode_pcm, encode_pcm
from runtime.audio.formats import AudioFormat, SampleFormat


def test_s16le_round_trip_preserves_shape_and_values() -> None:
    audio_format = AudioFormat(16000, 1, SampleFormat.PCM_S16LE)
    source = np.asarray([[-0.5], [0.0], [0.5]], dtype=np.float32)
    decoded = decode_pcm(encode_pcm(source, audio_format), audio_format)
    assert decoded.shape == (3, 1)
    np.testing.assert_allclose(decoded[:, 0], source[:, 0], atol=1 / 32768)


def test_stereo_pcm_is_interleaved_and_decoded_by_channel() -> None:
    audio_format = AudioFormat(48000, 2, SampleFormat.PCM_S16LE)
    source = np.asarray([[0.25, -0.25], [0.5, -0.5]], dtype=np.float32)
    decoded = decode_pcm(encode_pcm(source, audio_format), audio_format)
    np.testing.assert_allclose(decoded, source, atol=1 / 32768)


def test_decode_rejects_incomplete_sample_frame() -> None:
    with pytest.raises(ValueError, match="incomplete"):
        decode_pcm(b"\x00", AudioFormat(16000))


def test_float_pcm_rejects_out_of_range_samples() -> None:
    audio_format = AudioFormat(16000, 1, SampleFormat.PCM_F32LE)
    with pytest.raises(ValueError, match="normalized"):
        decode_pcm(np.asarray([1.5], dtype="<f4").tobytes(), audio_format)
