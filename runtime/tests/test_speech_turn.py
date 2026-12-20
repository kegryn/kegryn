"""Speech timing and exact PCM ownership across Silero windows."""

import pytest
from runtime.audio.vad import VADResult
from runtime.turns.controller import SpeechTurn
from runtime.turns.detection import SpeechConfig

VOICE = VADResult(0.99, True)
QUIET = VADResult(0.01, False)


@pytest.mark.parametrize("rate", [8000, 16000])
def test_partial_windows_preserve_exact_onset_and_reset_silence(rate: int) -> None:
    turn = SpeechTurn(SpeechConfig(pre_roll_ms=75))
    scores = [QUIET] * 7 + [VOICE] * 3 + [QUIET] * 9 + [VOICE] + [QUIET] * 12
    width = rate * 32 * 2 // 1000
    frame = rate * 20 * 2 // 1000
    data = b"".join(bytes([i]) * width for i in range(len(scores)))
    parts = []
    for start in range(0, len(data), frame):
        complete = scores[start // width : (start + frame) // width]
        parts.extend(turn.segments(data[start : start + frame], complete, rate, playing=False))
    assert sum(onset for _, onset, _ in parts) == 1
    assert (
        b"".join(audio for audio, _, _ in parts)
        == data[7 * width - rate * 75 * 2 // 1000 : 30 * width]
    )
    assert [end for _, _, end in parts if end is not None] == [0.736]
    assert not turn.active


@pytest.mark.parametrize(("voiced", "silent"), [(3, 10), (5, 11), (30, 16), (100, 16)])
def test_adaptive_endpoint_is_bounded(voiced: int, silent: int) -> None:
    turn = SpeechTurn()
    for score in [VOICE] * voiced + [QUIET] * (silent - 1):
        assert turn.advance(score) is None
    assert turn.active
    assert turn.advance(QUIET) == pytest.approx((voiced + silent) * 0.032)
    assert not turn.active


def test_barge_in_requires_uninterrupted_speech_and_is_per_call() -> None:
    turn, other = SpeechTurn(), SpeechTurn()
    for score in [VOICE] * 4 + [QUIET] + [VOICE] * 4:
        turn.advance(score, playing=True)
        assert not turn.active
    turn.advance(VOICE, playing=True)
    assert turn.active
    assert not other.active


def test_two_turns_in_one_batch_exclude_noise_and_trailing_audio() -> None:
    turn = SpeechTurn(
        SpeechConfig(pre_roll_ms=0, min_speech_ms=65, min_silence_ms=96, max_silence_ms=96)
    )
    scores = [VOICE] * 2 + [QUIET] + [VOICE] * 3 + [QUIET] * 3 + [VOICE] * 5 + [QUIET] * 4
    audio = b"".join(bytes([i]) * 512 for i in range(len(scores)))
    assert list(turn.segments(audio, scores, 8000, playing=False)) == [
        (audio[3 * 512 : 9 * 512], True, 0.192),
        (audio[9 * 512 : 17 * 512], True, 0.256),
    ]


@pytest.mark.parametrize(
    "options",
    [
        {"min_speech_ms": 0},
        {"barge_in_ms": 513},
        {"pre_roll_ms": -1},
        {"max_silence_ms": 160},
        {"max_silence_ms": 640},
    ],
)
def test_invalid_durations(options: dict[str, int]) -> None:
    with pytest.raises(ValueError):
        SpeechConfig(**options)
