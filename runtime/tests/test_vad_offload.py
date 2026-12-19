"""Tests for VAD window batching and executor offload."""

import asyncio
from pathlib import Path

import numpy as np
import onnxruntime as ort
import pytest
from runtime.audio import vad as vad_module
from runtime.audio.vad import SileroVAD
from runtime.execution import NativePool

_WINDOW = 512
_CONTEXT = 64


class _Named:
    def __init__(self, name: str) -> None:
        self.name = name


class _FakeSession:
    """Records each inference so tests can assert order and shapes."""

    def __init__(self) -> None:
        self.inputs: list[np.ndarray] = []
        self.states: list[np.ndarray] = []

    def get_outputs(self) -> list[_Named]:
        return [_Named("output"), _Named("stateN")]

    def run(self, _outputs: None, feed: dict[str, np.ndarray]) -> list[np.ndarray]:
        self.inputs.append(np.asarray(feed["input"]))
        self.states.append(np.asarray(feed["state"]))
        probability = len(self.inputs) / 10
        return [
            np.asarray([[probability]]),
            np.asarray(feed["state"], dtype=np.float32) + 1.0,
        ]


def _vad(session: _FakeSession, workers: int = 4) -> SileroVAD:
    vad = SileroVAD.__new__(SileroVAD)
    vad._session = session
    vad._pool = NativePool("silero", workers)
    vad.threshold = 0.5
    vad._states = {}
    vad._states_lock = asyncio.Lock()
    return vad


def _count_worker_hops(monkeypatch: pytest.MonkeyPatch) -> list[int]:
    hops: list[int] = []
    real_run = NativePool.run

    async def counting_run(func, *args, **kwargs):  # type: ignore[no-untyped-def]
        hops.append(1)
        return await real_run(func, *args, **kwargs)

    monkeypatch.setattr(NativePool, "run", counting_run)
    return hops


def test_chunk_windows_are_scored_in_one_worker_hop(monkeypatch: pytest.MonkeyPatch) -> None:
    async def scenario() -> None:
        session = _FakeSession()
        vad = _vad(session)
        hops = _count_worker_hops(monkeypatch)
        rng = np.random.default_rng(7)
        audio = rng.uniform(-0.5, 0.5, _WINDOW * 6).astype(np.float32)

        results = await vad.process("call", audio)

        assert len(results) == 6
        assert hops == [1], "all windows of one chunk must share a single executor hop"
        # Order is preserved: the fake returns an increasing probability per call.
        assert [round(item.probability, 6) for item in results] == [0.1, 0.2, 0.3, 0.4, 0.5, 0.6]
        assert [item.is_speech for item in results] == [False, False, False, False, True, True]
        # Recurrent state is carried from the last window of the chunk, not reset per window.
        assert np.allclose(session.states[-1], np.full((2, 1, 128), 5.0, dtype=np.float32))
        await vad.close()
        with pytest.raises(RuntimeError, match="closed"):
            await vad.process("late", audio[:1])
        assert not vad._states

    asyncio.run(scenario())


def test_windows_carry_previous_window_as_context(monkeypatch: pytest.MonkeyPatch) -> None:
    async def scenario() -> None:
        session = _FakeSession()
        vad = _vad(session)
        first = np.arange(_WINDOW, dtype=np.float32) / _WINDOW
        second = -first
        third = first * 0.5

        await vad.process("call", first)
        # A second chunk re-uses the tail of the previous window as model context.
        await vad.process("call", np.concatenate((second, third)))

        assert len(session.inputs) == 3
        assert session.inputs[0].shape == (1, _WINDOW + _CONTEXT)
        assert np.allclose(session.inputs[0][0, :_CONTEXT], 0.0)
        assert np.allclose(session.inputs[1][0], np.concatenate((first[-_CONTEXT:], second)))
        assert np.allclose(session.inputs[2][0], np.concatenate((second[-_CONTEXT:], third)))
        await vad.close()

    asyncio.run(scenario())


def test_partial_window_is_buffered_for_the_next_chunk(monkeypatch: pytest.MonkeyPatch) -> None:
    async def scenario() -> None:
        session = _FakeSession()
        vad = _vad(session)
        hops = _count_worker_hops(monkeypatch)
        rng = np.random.default_rng(11)

        partial = await vad.process(
            "call", rng.uniform(-0.5, 0.5, _WINDOW + 100).astype(np.float32)
        )
        assert len(partial) == 1
        assert hops == [1]

        # Nothing complete: no inference and no executor hop at all.
        rest = await vad.process(
            "call", rng.uniform(-0.5, 0.5, _WINDOW - 100 - 1).astype(np.float32)
        )
        assert rest == []
        assert hops == [1]
        assert len(session.inputs) == 1

        tail = await vad.process("call", rng.uniform(-0.5, 0.5, 1).astype(np.float32))
        assert len(tail) == 1
        assert hops == [1, 1]
        await vad.close()

    asyncio.run(scenario())


def test_unapproved_model_rejected_before_inference(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    path = tmp_path / "model.onnx"
    path.write_bytes(b"wrong model")
    monkeypatch.setattr(
        ort, "InferenceSession", lambda *a, **kw: pytest.fail("loaded untrusted model")
    )
    with pytest.raises(ValueError, match="checksum mismatch"):
        SileroVAD(path)


def test_silero_warmup_rejects_invalid_recurrent_state(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    import hashlib

    class BrokenSession(_FakeSession):
        def get_inputs(self) -> list[_Named]:
            return [_Named(name) for name in ("input", "state", "sr")]

        def run(self, outputs: None, feed: dict[str, np.ndarray]) -> list[np.ndarray]:
            return [np.array([0.1]), np.zeros((2, 1, 64))]

    path = tmp_path / "model.onnx"
    path.write_bytes(b"fixture")
    monkeypatch.setattr(vad_module, "SILERO_SHA256", hashlib.sha256(b"fixture").hexdigest())
    monkeypatch.setattr(ort, "InferenceSession", lambda *a, **kw: BrokenSession())
    with pytest.raises(ValueError, match="invalid Silero output"):
        SileroVAD(path)


def test_silero_limits_native_jobs_across_cancelled_calls() -> None:
    import threading

    async def scenario() -> None:
        entered = asyncio.Event()
        release = threading.Event()
        loop = asyncio.get_running_loop()

        class BlockingSession(_FakeSession):
            def run(self, outputs: None, feed: dict[str, np.ndarray]) -> list[np.ndarray]:
                loop.call_soon_threadsafe(entered.set)
                assert release.wait(3)
                return super().run(outputs, feed)

        session = BlockingSession()
        vad = _vad(session, 1)
        samples = np.zeros(_WINDOW, dtype=np.float32)
        first = asyncio.create_task(vad.process("a", samples))
        try:
            await asyncio.wait_for(entered.wait(), 1)
            first.cancel()
            with pytest.raises(asyncio.CancelledError):
                await first
            second = asyncio.create_task(vad.process("b", samples))
            await asyncio.sleep(0)
            assert vad._pool._slots.locked() and not second.done()
            release.set()
            await asyncio.wait_for(second, 1)
            assert len(session.inputs) == 2
            assert all(not state.any() for state in session.states)
        finally:
            release.set()
            await vad.close()

    asyncio.run(scenario())


def test_concurrent_telephony_latency(monkeypatch: pytest.MonkeyPatch) -> None:
    """Optional local benchmark with the production model and a PCMU recording."""
    import os
    from time import perf_counter

    from runtime.audio.codecs import decode_g711
    from runtime.bootstrap import telephony_audio
    from runtime.config import WorkerConfig

    if not os.getenv("SILERO_VAD_MODEL") or not os.getenv("VOICE_TEST_PCMU"):
        pytest.skip("set SILERO_VAD_MODEL and VOICE_TEST_PCMU to run the audio benchmark")
    data = Path(os.environ["VOICE_TEST_PCMU"]).read_bytes()
    assert data
    data = (data * (16000 // len(data) + 1))[:16000]

    async def measure(rate: int) -> None:
        monkeypatch.setenv("RUNTIME_INPUT_RATE", str(rate))
        monkeypatch.delenv("RUNTIME_SOXR_QUALITY", raising=False)
        monkeypatch.setenv("RUNTIME_VAD_CONCURRENCY", "4")
        source = telephony_audio(WorkerConfig.from_env())
        batches: list[float] = []
        first = None
        try:
            for offset in range(0, len(data), 160):
                pcm = decode_g711(data[offset : offset + 160], 0)
                started = perf_counter()
                results = await asyncio.gather(*(source.process(str(i), pcm) for i in range(32)))
                batches.append((perf_counter() - started) * 1000)
                if first is None and results[0].vad:
                    first = len(batches)
                assert all(result.vad == results[0].vad for result in results)
            print(
                f"{rate} Hz, first VAD packet {first}, "
                f"32-call batch p95 {np.percentile(batches, 95):.2f} ms"
            )
            assert first is not None and first == 2
        finally:
            await source.close()

    for rate in (8000, 16000):
        asyncio.run(measure(rate))


def test_failed_batch_preserves_partial_audio(monkeypatch: pytest.MonkeyPatch) -> None:
    async def scenario() -> None:
        session = _FakeSession()
        vad = _vad(session)
        prefix = np.full(100, 0.5, dtype=np.float32)
        tail = np.zeros(_WINDOW - 100, dtype=np.float32)
        assert await vad.process("call", prefix) == []

        def fail(*args):
            raise RuntimeError("inference failed")

        with monkeypatch.context() as patch:
            patch.setattr(vad, "_score_windows", fail)
            with pytest.raises(RuntimeError, match="inference failed"):
                await vad.process("call", np.ones(_WINDOW + 10, dtype=np.float32))

        assert len(await vad.process("call", tail)) == 1
        assert np.array_equal(session.inputs[-1][0, _CONTEXT:], np.concatenate((prefix, tail)))
        assert not session.inputs[-1][0, :_CONTEXT].any()
        await vad.close()

    asyncio.run(scenario())


def test_large_inference_yields_to_waiting_call() -> None:
    import threading

    async def scenario() -> None:
        started = asyncio.Event()
        release = threading.Event()
        loop = asyncio.get_running_loop()

        class SlowFirst(_FakeSession):
            def run(self, outputs, feed):
                if not self.inputs:
                    loop.call_soon_threadsafe(started.set)
                    assert release.wait(3)
                return super().run(outputs, feed)

        session = SlowFirst()
        vad = _vad(session, 1)
        try:
            long = asyncio.create_task(
                vad.process("long", np.zeros(16 * _WINDOW, dtype=np.float32))
            )
            await asyncio.wait_for(started.wait(), 1)
            short = asyncio.create_task(vad.process("short", np.ones(_WINDOW, dtype=np.float32)))
            await asyncio.sleep(0)
            release.set()
            await asyncio.wait_for(asyncio.gather(long, short), 2)
            assert session.inputs[8][0, -1] == 1
            assert not session.states[8].any()
            assert np.all(session.states[9] == 8)
        finally:
            release.set()
            await vad.close()

    asyncio.run(scenario())
