"""Voice worker defaults and deployment overrides."""

import pytest
from runtime.audio.turns import SpeechConfig
from runtime.config import WorkerConfig


def test_worker_defaults_preserve_native_telephony() -> None:
    settings = WorkerConfig.from_env({"SILERO_VAD_MODEL": "model.onnx"})
    assert settings.input_rate == 8000
    assert settings.soxr_quality == "QQ"
    assert settings.speech == SpeechConfig()
    assert settings.privacy_timeout_ms == 500
    assert settings.max_sessions == 32


def test_worker_reads_audio_and_privacy_settings_together() -> None:
    settings = WorkerConfig.from_env(
        {
            "SILERO_VAD_MODEL": "model.onnx",
            "RUNTIME_INPUT_RATE": "16000",
            "RUNTIME_SOXR_QUALITY": " hq ",
            "RUNTIME_VAD_THRESHOLD": "0.7",
            "RUNTIME_VAD_PRE_ROLL_MS": "80",
            "RUNTIME_PRIVACY_CONCURRENCY": "3",
            "RUNTIME_MAX_SESSIONS": "10",
        }
    )
    assert settings.input_rate == 16000
    assert settings.soxr_quality == "HQ"
    assert settings.vad_threshold == 0.7
    assert settings.speech.pre_roll_ms == 80
    assert settings.privacy_concurrency == 3
    assert settings.max_sessions == 10


@pytest.mark.parametrize(
    ("key", "value"),
    [
        ("SILERO_VAD_MODEL", ""),
        ("RUNTIME_INPUT_RATE", "48000"),
        ("RUNTIME_VAD_THRESHOLD", "nan"),
        ("RUNTIME_VAD_CONCURRENCY", "0"),
        ("RUNTIME_SOXR_QUALITY", "fast"),
        ("RUNTIME_MAX_SESSIONS", "-1"),
        ("RUNTIME_PRIVACY_CONCURRENCY", "9"),
        ("RUNTIME_PRIVACY_TIMEOUT_MS", "500ms"),
    ],
)
def test_invalid_settings_identify_the_variable(key: str, value: str) -> None:
    with pytest.raises(ValueError, match=key):
        WorkerConfig.from_env({"SILERO_VAD_MODEL": "model.onnx", key: value})
