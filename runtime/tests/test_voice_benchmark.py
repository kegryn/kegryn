"""Verify loopback benchmark accounting without starting a worker."""

from argparse import Namespace
from types import SimpleNamespace

from scripts.benchmarks.voice_benchmark import match_replies, summarize


def test_duplicate_late_and_early_packets_do_not_fill_missing_turns():
    calls = [
        SimpleNamespace(ends=[1, 6], replies=[0, 1.5, 1.75, 8.1]),
        SimpleNamespace(ends=[1, 6], replies=[6.25]),
    ]
    delays, turns, unmatched = match_replies(calls, 2)
    assert turns == [1, 1]
    assert delays == [500, 250]
    assert unmatched == 3


def test_empty_worker_cannot_hide_behind_successful_latency_samples():
    args = Namespace(calls=4, workers=2, turns=1, faults=False)
    counts = dict(
        sent=200,
        received=200,
        unmatched_replies=0,
        stt_disconnects=0,
        injected_failures=0,
        audio_ingress_failures=0,
        audio_discarded_chunks=0,
    )
    report = summarize(args, [({}, counts, [100, 200], [2]), ({}, counts, [], [0])])
    assert report["latency_ms"]["p95"] == 195
    assert report["received"] == 400
    assert not report["complete"]


def test_fault_mode_requires_successful_recovery():
    args = Namespace(calls=1, workers=1, turns=4, faults=True)
    counts = dict(
        sent=400,
        received=400,
        unmatched_replies=0,
        stt_disconnects=1,
        injected_failures=2,
        audio_ingress_failures=0,
        audio_discarded_chunks=0,
    )
    assert summarize(args, [({}, counts, [100, 120, 200, 210], [1, 1, 1, 1])])["complete"]
    assert not summarize(args, [({}, counts, [100], [1, 0, 0, 0])])["complete"]


def test_synchronized_reports_require_distinct_hosts_and_aligned_workers():
    import pytest
    from scripts.benchmarks.voice_benchmark import merge_hosts

    a = dict(
        host_id="a",
        calls=50,
        workers=1,
        turns=1,
        faults=False,
        start_at=100,
        audio_sha256="fixture",
        profiles=[dict(started_at=100.1)],
        replies_per_turn=[50],
        latency_ms={"p95": 800},
        rtp_playout_gaps=0,
        complete=True,
    )
    b = dict(a, host_id="b")
    assert merge_hosts([a, b], 100)["replies_per_turn"] == [100]
    assert not merge_hosts([a, dict(b, complete=False)], 100)["complete"]
    for invalid in [
        a,
        dict(b, start_at=101),
        dict(b, audio_sha256="other"),
        dict(b, profiles=[dict(started_at=101)]),
    ]:
        with pytest.raises(ValueError):
            merge_hosts([a, invalid], 100)
