"""Silero VAD inference using an externally provisioned ONNX model."""

from __future__ import annotations

import asyncio
import hashlib
import logging
from collections.abc import Iterator, Sequence
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import numpy as np
import onnxruntime as ort
from numpy.typing import NDArray

from ..execution import NativePool
from ..telemetry.metrics import MetricRegistry

# silero-vad 6.3 wheel, silero_vad/data/silero_vad.onnx (dual-rate).
SILERO_VERSION = "6.3"
SILERO_SHA256 = "f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31"

FloatAudio = NDArray[np.float32]
VAD_WINDOW_SAMPLES = {8000: 256, 16000: 512}


@dataclass(frozen=True, slots=True)
class VADResult:
    """Speech probability for one model window."""

    probability: float
    is_speech: bool


@dataclass(slots=True)
class _VADState:
    sample_rate: int
    history: FloatAudio
    recurrent: FloatAudio = field(default_factory=lambda: np.zeros((2, 1, 128), dtype=np.float32))
    lock: asyncio.Lock = field(default_factory=asyncio.Lock)


class SileroVAD:
    """Session-isolated Silero VAD with inference offloaded from the event loop.

    The model is supplied by the deployer; startup never downloads model artifacts.
    """

    _CONTEXT = {8000: 32, 16000: 64}

    def __init__(
        self,
        model_path: str | Path,
        *,
        threshold: float = 0.5,
        providers: list[str] | None = None,
        max_concurrency: int = 4,
        metrics: MetricRegistry | None = None,
    ) -> None:
        if not 0.0 < threshold < 1.0:
            raise ValueError("threshold must be between 0 and 1")
        if not 1 <= max_concurrency <= 64:
            raise ValueError("Silero concurrency must be between 1 and 64")
        path = Path(model_path)
        if not path.is_file():
            raise FileNotFoundError(f"Silero VAD model not found: {path}")
        model = path.read_bytes()
        if hashlib.sha256(model).hexdigest() != SILERO_SHA256:
            raise ValueError(f"Silero VAD {SILERO_VERSION} model checksum mismatch")
        options = ort.SessionOptions()
        options.intra_op_num_threads = 1
        options.inter_op_num_threads = 1
        self._session = ort.InferenceSession(
            model, sess_options=options, providers=providers or ["CPUExecutionProvider"]
        )
        self.threshold = threshold
        self._states: dict[str, _VADState] = {}
        self._states_lock = asyncio.Lock()
        self._input_names = {item.name for item in self._session.get_inputs()}
        if not {"input", "state", "sr"}.issubset(self._input_names):
            raise ValueError(f"unsupported Silero ONNX inputs: {sorted(self._input_names)}")

        for rate, window in VAD_WINDOW_SAMPLES.items():
            samples = np.zeros(window + self._CONTEXT[rate], dtype=np.float32)
            state = np.zeros((2, 1, 128), dtype=np.float32)
            probability, recurrent = self._infer(samples, state, rate)
            if (
                not 0 <= probability <= 1
                or recurrent.shape != state.shape
                or not np.isfinite(recurrent).all()
            ):
                raise ValueError(f"invalid Silero output at {rate} Hz")
        self._pool = NativePool("silero", max_concurrency, metrics)
        logging.getLogger(__name__).info(
            "Validated Silero VAD %s sha256=%s", SILERO_VERSION, SILERO_SHA256
        )

    async def _state_for(self, session_id: str, sample_rate: int) -> _VADState:
        if not session_id:
            raise ValueError("session_id must not be empty")
        async with self._states_lock:
            if self._pool.closed:
                raise RuntimeError("inference pool closed")
            state = self._states.get(session_id)
            if state is None:
                state = _VADState(
                    sample_rate=sample_rate,
                    history=np.zeros(self._CONTEXT[sample_rate], dtype=np.float32),
                )
                self._states[session_id] = state
            elif state.sample_rate != sample_rate:
                raise ValueError("sample rate cannot change during an active VAD session")
            return state

    async def process(
        self, session_id: str, samples: FloatAudio, sample_rate: int = 16000
    ) -> list[VADResult]:
        """Consume arbitrary-sized mono chunks and evaluate complete model windows.

        Score consecutive windows in bounded batches. The model is recurrent and only produces one
        probability per input row, so the windows still run one ONNX inference at
        a time, in order, sharing this session's state.
        """
        if sample_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("Silero VAD supports 8000 Hz and 16000 Hz audio")
        audio = np.asarray(samples, dtype=np.float32).reshape(-1)
        if audio.size == 0:
            return []
        if not (-1.0 <= audio.min() and audio.max() <= 1.0):
            raise ValueError("VAD input must contain finite normalized samples in [-1, 1]")
        state = await self._state_for(session_id, sample_rate)
        async with state.lock:
            # Commit buffered samples together with inference so a failed
            # batch cannot shift the PCM boundaries tracked by SpeechTurn.
            # One owned array per batch. Adjacent windows overlap by the
            # context length and remain safe if the caller reuses its PCM.
            batch = np.concatenate((state.history, audio))
            window, context_size = VAD_WINDOW_SAMPLES[sample_rate], self._CONTEXT[sample_rate]
            complete = (batch.size - context_size) // window * window
            if not complete:
                state.history = batch
                return []
            # Yield capacity after at most 256 ms of speech. Commit recurrent
            # state only once every slice of this chunk has succeeded.
            recurrent = state.recurrent
            results = []
            quantum = 8 * window
            for offset in range(0, complete, quantum):
                inputs = [
                    batch[start : start + context_size + window]
                    for start in range(offset, min(complete, offset + quantum), window)
                ]
                probabilities, recurrent = await self._pool.run(
                    self._score_windows, inputs, recurrent, sample_rate
                )
                results.extend(VADResult(value, value >= self.threshold) for value in probabilities)
            state.recurrent = recurrent
            state.history = batch[complete:].copy()
            return results

    def _score_windows(
        self, model_inputs: Sequence[FloatAudio], recurrent: FloatAudio, sample_rate: int
    ) -> tuple[list[float], FloatAudio]:
        """Score prepared windows in order, carrying recurrent state between them."""
        probabilities: list[float] = []
        for model_input in model_inputs:
            probability, recurrent = self._infer(model_input, recurrent, sample_rate)
            probabilities.append(probability)
        return probabilities, recurrent

    def _infer(
        self, audio: FloatAudio, recurrent: FloatAudio, sample_rate: int
    ) -> tuple[float, FloatAudio]:
        outputs: dict[str, Any] = self._session.run(
            None,
            {
                "input": audio.reshape(1, -1),
                "state": recurrent,
                "sr": np.asarray(sample_rate, dtype=np.int64),
            },
        )
        names = [item.name for item in self._session.get_outputs()]
        values = dict(zip(names, outputs, strict=True))
        probability = float(np.asarray(values["output"]).reshape(-1)[0])
        return probability, np.asarray(values["stateN"], dtype=np.float32)

    async def reset(self, session_id: str) -> None:
        async with self._states_lock:
            self._states.pop(session_id, None)

    async def close(self) -> None:
        async with self._states_lock:
            self._states.clear()
        await self._pool.close()


@dataclass(frozen=True, slots=True)
class SpeechConfig:
    """Durations in milliseconds, evaluated on Silero's 32 ms audio clock."""

    min_speech_ms: int = 96
    barge_in_ms: int = 160
    pre_roll_ms: int = 160
    min_silence_ms: int = 320
    max_silence_ms: int = 512

    def __post_init__(self) -> None:
        if not 32 <= self.min_speech_ms <= 512 or not 32 <= self.barge_in_ms <= 512:
            raise ValueError("speech and barge-in durations must be 32–512 ms")
        if not 0 <= self.pre_roll_ms <= 500:
            raise ValueError("pre-roll must be 0–500 ms")
        if not 96 <= self.min_silence_ms <= self.max_silence_ms <= 512:
            raise ValueError("silence durations must satisfy 96 <= minimum <= maximum <= 512 ms")


@dataclass(slots=True)
class SpeechTurn:
    """One call's onset, endpoint and normalized mono PCM16 history."""

    config: SpeechConfig = field(default_factory=SpeechConfig)
    _candidate_ms: int = 0
    _duration_ms: int = 0
    _silence_ms: int = 0
    _voiced_ms: int = 0
    _pending: bytes = b""
    _history: bytearray = field(default_factory=bytearray)

    @property
    def active(self) -> bool:
        return self._duration_ms > 0

    def advance(self, detection: VADResult, *, playing: bool = False) -> float | None:
        if not self.active:
            self._candidate_ms = self._candidate_ms + 32 if detection.is_speech else 0
            required = self.config.min_speech_ms
            if playing:
                required = max(required, self.config.barge_in_ms)
            if self._candidate_ms >= required:
                self._duration_ms = self._voiced_ms = self._candidate_ms
                self._candidate_ms = 0
            return None

        self._duration_ms += 32
        if detection.is_speech:
            self._voiced_ms += 32
            self._silence_ms = 0
            return None

        self._silence_ms += 32
        # Short answers end quickly. Allow one more silent window for each
        # 160 ms of voiced audio, capped to keep the pause budget bounded.
        endpoint = min(
            self.config.max_silence_ms,
            self.config.min_silence_ms + (self._voiced_ms // 160) * 32,
        )
        if self._silence_ms < endpoint:
            return None
        duration = self._duration_ms / 1000
        self._duration_ms = self._silence_ms = self._voiced_ms = 0
        return duration

    def segments(
        self, pcm: bytes, detections: Sequence[VADResult], rate: int, *, playing: bool
    ) -> Iterator[tuple[bytes, bool, float | None]]:
        """Yield ordered audio, onset and optional end duration at window boundaries."""
        width = VAD_WINDOW_SAMPLES[rate] * 2
        data = self._pending + pcm
        complete = len(detections) * width
        if not complete <= len(data) < complete + width:
            raise ValueError("PCM and Silero windows are out of sync")
        self._pending = data[complete:]
        output = bytearray()
        onset = False
        for index, detection in enumerate(detections):
            window = data[index * width : (index + 1) * width]
            was_active = self.active
            duration = self.advance(detection, playing=playing)
            if not was_active:
                self._history.extend(window)
                if not self.active:
                    keep = (self.config.pre_roll_ms + self._candidate_ms) * rate * 2 // 1000
                    del self._history[: max(0, len(self._history) - keep)]
                    continue
                onset = True
                output.extend(self._history)
                self._history.clear()
            else:
                output.extend(window)
            if duration is not None:
                yield bytes(output), onset, duration
                output.clear()
                onset = False
                playing = True
        if output:
            yield bytes(output), onset, None
