"""Speech timing and exact PCM ownership across Silero windows."""

import pytest
from runtime.audio.vad import VADResult
from runtime.turns.controller import TurnController
from runtime.turns.detection import SpeechConfig

VOICE = VADResult(0.99, True)
QUIET = VADResult(0.01, False)


@pytest.mark.parametrize("rate", [8000, 16000])
def test_partial_windows_preserve_exact_onset_and_reset_silence(rate: int) -> None:
    turn = TurnController(SpeechConfig(pre_roll_ms=75))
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
    turn = TurnController()
    for score in [VOICE] * voiced + [QUIET] * (silent - 1):
        assert turn.advance(score) is None
    assert turn.active
    assert turn.advance(QUIET) == pytest.approx((voiced + silent) * 0.032)
    assert not turn.active


def test_barge_in_requires_uninterrupted_speech_and_is_per_call() -> None:
    turn, other = TurnController(), TurnController()
    for score in [VOICE] * 4 + [QUIET] + [VOICE] * 4:
        turn.advance(score, playing=True)
        assert not turn.active
    turn.advance(VOICE, playing=True)
    assert turn.active
    assert not other.active


def test_two_turns_in_one_batch_exclude_noise_and_trailing_audio() -> None:
    turn = TurnController(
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


def test_endpoint_hints_respect_silence_floor_and_expire_on_resumed_speech():
    turn = TurnController()
    for _ in range(30):
        turn.advance(VOICE)
    old = turn.endpoint
    old.confirmed = True
    for _ in range(9):
        assert turn.advance(QUIET) is None
    turn.advance(VOICE)
    assert not turn.endpoint.confirmed
    for _ in range(15):
        assert turn.advance(QUIET) is None
    assert turn.advance(QUIET) is not None
    assert turn.end_reason == "silence"

    for _ in range(30):
        turn.advance(VOICE)
    old.confirmed = True
    assert not turn.endpoint.confirmed
    for _ in range(9):
        assert turn.advance(QUIET) is None
    turn.endpoint.confirmed = True
    assert turn.advance(QUIET) == pytest.approx(1.28)
    assert turn.end_reason == "stt_endpoint"


def test_brief_playback_gap_and_weak_speech_do_not_trigger_false_barge_in():
    turn = TurnController()
    turn.advance(VOICE, playing=True)
    for _ in range(3):
        turn.advance(VOICE, playing=False)
    assert not turn.active
    turn.advance(QUIET)
    weak = VADResult(0.55, True)
    for _ in range(6):
        turn.advance(weak, playing=True)
        assert not turn.active
    turn.advance(weak, playing=True)
    assert turn.active


def test_conversation_idle_is_once_per_pause_and_independent_of_media_loss():
    from runtime.turns.idle import ConversationIdle, media_idle

    idle = ConversationIdle()
    assert not idle.poll(100)
    idle.observe(100, busy=False)
    idle.observe(108, busy=True)
    assert not idle.poll(110)
    assert idle.poll(118)
    assert not media_idle(118, 108)
    idle.observe(121, busy=False)
    assert not idle.poll(150)
    idle.observe(152, busy=True)
    assert idle.poll(162)


def test_repeated_mid_sentence_pauses_extend_only_the_current_turn():
    turn = TurnController()
    for score in [VOICE] * 3 + ([QUIET] * 6 + [VOICE]) * 2:
        assert turn.advance(score) is None
    # Five voiced windows would normally end after eleven silent windows.
    for _ in range(12):
        assert turn.advance(QUIET) is None
    assert turn.advance(QUIET) is not None
    for score in [VOICE] * 5 + [QUIET] * 10:
        assert turn.advance(score) is None
    assert turn.advance(QUIET) is not None
