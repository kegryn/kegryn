"""Silence boundaries depend only on complete Silero windows."""

import pytest
from runtime.audio.vad import SpeechTurn, VADResult


@pytest.mark.parametrize("rate", [8000, 16000])
def test_speech_resets_consecutive_silence_and_turns_are_isolated(rate: int) -> None:
    turn, other = SpeechTurn(), SpeechTurn()
    speech = VADResult(0.99, True)
    silence = VADResult(0.01, False)
    for _ in range(2):
        assert turn.advance(speech, rate) is None
        for _ in range(15):
            assert turn.advance(silence, rate) is None
            assert other.advance(silence, rate) is None
        assert turn.active
        assert not other.active
    assert turn.advance(silence, rate) == pytest.approx(33 * 0.032)
    assert not turn.active
    assert turn.advance(silence, rate) is None
    assert not turn.active
