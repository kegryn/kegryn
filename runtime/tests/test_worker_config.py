"""Voice worker defaults and deployment overrides."""

import pytest
from runtime.config import WorkerConfig
from runtime.turns.detection import SpeechConfig

from runtime import config


def test_worker_defaults_preserve_native_telephony() -> None:
    settings = WorkerConfig.from_env({})
    assert settings.model_path == "/run/models/silero.onnx"
    assert settings.input_rate == 8000
    assert settings.soxr_quality == "QQ"
    assert settings.speech == SpeechConfig()
    assert settings.privacy_timeout_ms == 500
    assert settings.max_sessions == 32


def test_worker_only_reads_session_limit():
    settings = WorkerConfig.from_env(
        {
            "RUNTIME_MAX_SESSIONS": "10",
            "RUNTIME_INPUT_RATE": "16000",
            "RUNTIME_PRIVACY_TIMEOUT_MS": "999",
        }
    )
    assert settings.max_sessions == 10
    assert settings.input_rate == 8000
    assert settings.privacy_timeout_ms == 500


def test_programmatic_overrides():
    settings = WorkerConfig(
        model_path="model.onnx",
        input_rate=16000,
        soxr_quality="HQ",
        speech=SpeechConfig(pre_roll_ms=80),
    )
    assert settings.input_rate == 16000
    assert settings.soxr_quality == "HQ"
    assert settings.speech.pre_roll_ms == 80


@pytest.mark.parametrize("value", ["0", "-1", "4294967296", "many"])
def test_invalid_session_limit(value):
    with pytest.raises(ValueError, match="RUNTIME_MAX_SESSIONS"):
        WorkerConfig.from_env({"RUNTIME_MAX_SESSIONS": value})


@pytest.mark.parametrize(
    ("key", "value"),
    [
        ("model_path", ""),
        ("input_rate", 48000),
        ("vad_threshold", float("nan")),
        ("vad_concurrency", 0),
        ("soxr_quality", "fast"),
        ("privacy_concurrency", 9),
        ("privacy_timeout_ms", 0),
    ],
)
def test_invalid_settings(key, value):
    with pytest.raises(ValueError, match=key):
        WorkerConfig(**{key: value})


@pytest.mark.parametrize(
    ("cores", "mib", "vad", "privacy"),
    [(0.5, 1536, 1, 1), (1, 1536, 1, 1), (2, 512, 2, 1), (2, 1536, 2, 2), (16, 4096, 4, 2)],
)
def test_automatic_pool_sizes(monkeypatch, cores, mib, vad, privacy):
    from io import StringIO

    monkeypatch.setattr(config, "cpu_budget", lambda: cores)
    monkeypatch.setattr(config.Path, "read_text", lambda path: str(mib * 1024 * 1024))
    monkeypatch.setattr(config.Path, "open", lambda path: StringIO("MemTotal: 8388608 kB"))
    settings = WorkerConfig.from_env({})
    assert settings.vad_concurrency == vad
    assert settings.privacy_concurrency == privacy
