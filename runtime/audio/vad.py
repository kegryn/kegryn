"""Silero VAD inference using an externally provisioned ONNX model."""

from __future__ import annotations

import asyncio
import hashlib
import logging
from collections.abc import Sequence
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import numpy as np
import onnxruntime as ort
from numpy.typing import NDArray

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
    recurrent: FloatAudio = field(default_factory=lambda: np.zeros((2, 1, 128), dtype=np.float32))
    context: FloatAudio = field(default_factory=lambda: np.zeros((0,), dtype=np.float32))
    pending: FloatAudio = field(default_factory=lambda: np.zeros((0,), dtype=np.float32))
    lock: asyncio.Lock = field(default_factory=asyncio.Lock)
    job: asyncio.Task[tuple[list[float], FloatAudio]] | None = None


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
    ) -> None:
        if not 0.0 < threshold < 1.0:
            raise ValueError("threshold must be between 0 and 1")
        if not 1 <= max_concurrency <= 64:
            raise ValueError("Silero concurrency must be between 1 and 64")
        self._slots = asyncio.BoundedSemaphore(max_concurrency)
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
        logging.getLogger(__name__).info(
            "Validated Silero VAD %s sha256=%s", SILERO_VERSION, SILERO_SHA256
        )

    async def _state_for(self, session_id: str, sample_rate: int) -> _VADState:
        if not session_id:
            raise ValueError("session_id must not be empty")
        async with self._states_lock:
            state = self._states.get(session_id)
            if state is None:
                state = _VADState(
                    sample_rate=sample_rate,
                    context=np.zeros(self._CONTEXT[sample_rate], dtype=np.float32),
                )
                self._states[session_id] = state
            elif state.sample_rate != sample_rate:
                raise ValueError("sample rate cannot change during an active VAD session")
            return state

    async def process(
        self, session_id: str, samples: FloatAudio, sample_rate: int = 16000
    ) -> list[VADResult]:
        """Consume arbitrary-sized mono chunks and evaluate complete model windows.

        Every complete window in the chunk is prepared up front and scored inside a
        single worker-thread hop, instead of handing each 32 ms window to the
        executor separately. The model is recurrent and only produces one
        probability per input row, so the windows still run one ONNX inference at
        a time, in order, sharing this session's state.
        """
        if sample_rate not in VAD_WINDOW_SAMPLES:
            raise ValueError("Silero VAD supports 8000 Hz and 16000 Hz audio")
        audio = np.asarray(samples, dtype=np.float32).reshape(-1)
        if audio.size == 0:
            return []
        if not np.isfinite(audio).all() or np.any(np.abs(audio) > 1.0):
            raise ValueError("VAD input must contain finite normalized samples in [-1, 1]")
        state = await self._state_for(session_id, sample_rate)
        async with state.lock:
            if state.job is not None:
                _, state.recurrent = await asyncio.shield(state.job)
                state.job = None
            state.pending = np.concatenate((state.pending, audio))
            window, context_size = VAD_WINDOW_SAMPLES[sample_rate], self._CONTEXT[sample_rate]
            model_inputs: list[FloatAudio] = []
            while state.pending.size >= window:
                chunk = state.pending[:window]
                state.pending = state.pending[window:]
                model_inputs.append(np.concatenate((state.context, chunk)).astype(np.float32))
                state.context = chunk[-context_size:].copy()
            if not model_inputs:
                return []
            await self._slots.acquire()
            job = asyncio.create_task(
                asyncio.to_thread(self._score_windows, model_inputs, state.recurrent, sample_rate)
            )
            job.add_done_callback(self._release_slot)
            state.job = job
            probabilities, state.recurrent = await asyncio.shield(job)
            state.job = None
            return [VADResult(value, value >= self.threshold) for value in probabilities]

    def _release_slot(self, job: asyncio.Task[tuple[list[float], FloatAudio]]) -> None:
        self._slots.release()
        if not job.cancelled():
            job.exception()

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
            state = self._states.get(session_id)
        if state is not None:
            async with state.lock:
                if state.job is not None:
                    await asyncio.gather(asyncio.shield(state.job), return_exceptions=True)
                async with self._states_lock:
                    if self._states.get(session_id) is state:
                        self._states.pop(session_id)

    async def close(self) -> None:
        async with self._states_lock:
            session_ids = tuple(self._states)
        await asyncio.gather(*(self.reset(session_id) for session_id in session_ids))


@dataclass(slots=True)
class SpeechTurn:
    """Accumulate Silero windows on the audio clock for one call."""

    samples: int = 0
    silence: int = 0

    @property
    def active(self) -> bool:
        return self.samples > 0

    def advance(self, detection: VADResult, sample_rate: int) -> float | None:
        """Return the duration when 500 ms of consecutive silence ends speech."""
        if not detection.is_speech and not self.active:
            return None
        window = VAD_WINDOW_SAMPLES[sample_rate]
        self.samples += window
        self.silence = 0 if detection.is_speech else self.silence + window
        if self.silence < sample_rate // 2:
            return None
        duration = self.samples / sample_rate
        self.samples = self.silence = 0
        return duration
