"""Tests for VAD window batching and executor offload."""

import asyncio

import numpy as np
import pytest
from runtime.audio import vad as vad_module
from runtime.audio.vad import SileroVAD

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


def _vad(session: _FakeSession) -> SileroVAD:
    vad = SileroVAD.__new__(SileroVAD)
    vad._session = session  # type: ignore[attr-defined]
    vad.threshold = 0.5  # type: ignore[attr-defined]
    vad._states = {}  # type: ignore[attr-defined]
    vad._states_lock = asyncio.Lock()  # type: ignore[attr-defined]
    return vad


def _count_worker_hops(monkeypatch: pytest.MonkeyPatch) -> list[int]:
    hops: list[int] = []
    real_to_thread = asyncio.to_thread

    async def counting_to_thread(func, *args, **kwargs):  # type: ignore[no-untyped-def]
        hops.append(1)
        return await real_to_thread(func, *args, **kwargs)

    monkeypatch.setattr(vad_module.asyncio, "to_thread", counting_to_thread)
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

    asyncio.run(scenario())
