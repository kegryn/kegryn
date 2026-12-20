"""Paced loopback PCMU calls with local STT, model and TTS stand-ins (Linux)."""

import argparse
import asyncio
import hashlib
import json
import logging
import multiprocessing
import os
import resource
import time
from bisect import bisect_right
from collections import Counter
from concurrent.futures import ProcessPoolExecutor
from contextlib import AsyncExitStack, suppress
from pathlib import Path

import numpy as np
import uvloop

from runtime.agents.model import Agent, AgentConfig
from runtime.audio.codecs import PACKET_MS, PACKET_SAMPLES, decode_g711
from runtime.bootstrap import telephony_audio
from runtime.config import WorkerConfig
from runtime.frames.audio import AudioFrame
from runtime.pipeline.pipeline import build_voice_pipeline
from runtime.privacy import (
    PIIAnonymizationProcessor,
    PresidioAnalyzer,
    PresidioAnonymizer,
    PrivacyConfig,
)
from runtime.providers.events import TextDelta, TranscriptEvent
from runtime.runtime import Runtime
from runtime.telemetry.export import monitor_loop
from runtime.transports.input import AudioInput
from runtime.transports.rtp import MediaLeg, RTPPacket

HOST = "127.0.0.1"
TICK = PACKET_MS / 1000
SILENCE = b"\xff" * PACKET_SAMPLES
PAUSE = 100


class FailureCounts(logging.Handler):
    """Record only failure classes, never call content."""

    def __init__(self):
        super().__init__()
        self.counts = Counter()

    def emit(self, record):
        if hasattr(record, "error_type"):
            self.counts[record.error_type] += 1


def recording():
    raw = Path(os.environ["VOICE_TEST_PCMU"]).read_bytes()
    samples = np.frombuffer(decode_g711(raw, 0), dtype="<i2")
    active = np.flatnonzero(np.abs(samples) > 300)
    if not active.size:
        raise ValueError("expected one audible PCMU utterance")
    count = int(active[-1]) // PACKET_SAMPLES + 1
    return [
        raw[i * PACKET_SAMPLES : (i + 1) * PACKET_SAMPLES].ljust(PACKET_SAMPLES, b"\xff")
        for i in range(count)
    ]


class Call(asyncio.DatagramProtocol):
    """Each successful reply is a single 20 ms packet."""

    def __init__(self, faults):
        self.faults = faults
        self.disconnected = False
        self.turn = 0
        self.ends = []
        self.replies = []
        self.injected = 0

    def datagram_received(self, data, addr):
        packet = RTPPacket.parse(data)
        if packet.payload_type == 0 and packet.payload != SILENCE:
            self.replies.append(time.monotonic())

    async def stream_transcribe(self, audio, **kwargs):
        async for _ in audio:
            if self.faults and not self.disconnected:
                self.disconnected = True
                raise ConnectionError("simulated early STT disconnect")
        await asyncio.sleep(0.05)
        self.turn += 1
        yield TranscriptEvent("Please check the time", True)

    async def stream_generate(self, prompt, **kwargs):
        await asyncio.sleep(0.1)
        if self.faults and self.turn == 2 and self.injected == 0:
            self.injected += 1
            raise ConnectionError("simulated model outage")
        yield TextDelta("It is noon.", True)

    async def stream_synthesize(self, text, *, session_id, sequence):
        await asyncio.sleep(0.05)
        if self.faults and self.turn == 3 and self.injected == 1:
            self.injected += 1
            raise ConnectionError("simulated TTS outage")
        yield AudioFrame(session_id, sequence, b"\x00\x40" * 480, 24000, 1)


def rss():
    return int(Path("/proc/self/statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE") // 1024


async def exercise(args):
    baseline = asyncio.all_tasks()
    failures = FailureCounts()
    settings = WorkerConfig.from_env(model_path=os.environ["SILERO_VAD_FILE"])
    if args.calls // args.workers > settings.max_sessions:
        raise ValueError("requested calls exceed RUNTIME_MAX_SESSIONS per worker")
    frames = recording()
    cycle = len(frames) + PAUSE
    runtime = Runtime()
    metrics = runtime.metrics
    source = AudioInput(telephony_audio(settings, metrics), speech=settings.speech)
    runtime.attach_audio_input(source)
    privacy_config = PrivacyConfig()
    pairs = [
        (PresidioAnalyzer(privacy_config), PresidioAnonymizer(privacy_config))
        for _ in range(settings.privacy_concurrency)
    ]
    privacy = PIIAnonymizationProcessor(
        *pairs[0], *pairs[1:], timeout_ms=settings.privacy_timeout_ms
    )
    loop = asyncio.get_running_loop()
    calls = []
    async with AsyncExitStack() as stack:
        logger = logging.getLogger("runtime.transports.input")
        logger.addHandler(failures)
        stack.callback(logger.removeHandler, failures)
        stack.push_async_callback(privacy.shutdown)
        await stack.enter_async_context(runtime)
        for i in range(args.calls // args.workers):
            sid = str(i)
            call = Call(args.faults)
            transport, _ = await loop.create_datagram_endpoint(
                lambda call=call: call, local_addr=(HOST, 0)
            )
            stack.callback(transport.close)
            leg = MediaLeg(sid, source, metrics)
            port = await leg.open(HOST, transport.get_extra_info("sockname")[1])
            stack.push_async_callback(leg.close)
            pipeline = build_voice_pipeline(
                call, call, call, leg.playback.output, privacy_processor=privacy
            )
            await runtime.create_session(
                sid, "test", composed=(Agent(AgentConfig("test", "Test")), pipeline)
            )
            await runtime.set_audio_output(sid, leg.playback)
            calls.append((call, transport, (HOST, port), leg))
        barrier.wait(timeout=120)
        if args.start_at:
            await asyncio.sleep(max(0, args.start_at - time.time()))
        started_at = time.time()
        if args.start_at and abs(started_at - args.start_at) > 0.25:
            raise RuntimeError("worker missed synchronized start by more than 250 ms")
        for _, _, _, leg in calls:
            leg.confirm_lease(loop.time() + args.turns * cycle * TICK + 30)
        monitor = asyncio.create_task(monitor_loop(metrics))
        cpu = time.process_time()
        start = time.monotonic()
        late = 0
        peak_queue = 0
        rss_samples = []
        task_samples = []
        dropped = delayed = duplicated = 0
        try:
            for seq in range(cycle * args.turns):
                target = start + seq * TICK
                await asyncio.sleep(max(0, target - time.monotonic()))
                late += int(time.monotonic() - target > TICK)
                pos = seq % cycle
                if pos == 0:
                    rss_samples.append(rss())
                    task_samples.append(len(asyncio.all_tasks() - baseline))
                payload = frames[pos] if pos < len(frames) else SILENCE
                packet = RTPPacket(
                    seq % 65536, seq * PACKET_SAMPLES % 2**32, 42, 0, payload
                ).encode()
                for call, transport, addr, _ in calls:
                    if args.degraded and pos % 100 == 40:
                        dropped += 1
                    elif args.degraded and pos % 25 == 7:
                        # Hold two packet intervals to force out-of-order arrival.
                        delayed += 1
                        loop.call_later(0.045, transport.sendto, packet, addr)
                    else:
                        transport.sendto(packet, addr)
                        if args.degraded and pos % 100 == 61:
                            duplicated += 1
                            transport.sendto(packet, addr)
                    if pos == len(frames) - 1:
                        call.ends.append(time.monotonic())
                peak_queue = max(peak_queue, source.queue_depth)
            active_gaps = int(metrics.counter("runtime_rtp_playout_gaps_total").value)
            await asyncio.sleep(0.15)
            # Include slow final playout without waiting indefinitely on a stalled leg.
            deadline = loop.time() + 1
            while any(leg.buffer.packets for *_, leg in calls) and loop.time() < deadline:
                await asyncio.sleep(TICK)
            await asyncio.wait_for(source.join(), 10)
        finally:
            monitor.cancel()
            with suppress(asyncio.CancelledError):
                await monitor
        elapsed = time.monotonic() - start
        counters = {
            k: int(metrics.counter("runtime_" + k + "_total").value)
            for k in (
                "audio_discarded_chunks",
                "audio_ingress_failures",
                "rtp_playout_gaps",
                "playback_underruns",
                "rtp_empty_ticks",
                "rtp_sequence_gaps",
                "rtp_silence_frames",
                "rtp_pause_samples",
                "event_loop_stalls",
            )
        }
        counters.update(
            first_audio_samples=metrics.histogram("runtime_speech_to_first_audio_seconds")
            .snapshot()
            .count,
            pending_rtp_packets=sum(len(leg.buffer.packets) for *_, leg in calls),
            active_gaps=active_gaps,
            drain_gaps=counters["rtp_playout_gaps"] - active_gaps,
            dropped=dropped,
            delayed=delayed,
            duplicated=duplicated,
            sent=cycle * args.turns * len(calls) - dropped,
            received=int(
                metrics.counter("runtime_rtp_received_total", {"outcome": "accepted"}).value
            ),
            late_ticks=late,
            ticks=cycle * args.turns,
            stt_disconnects=sum(c.disconnected for c, *_ in calls),
            injected_failures=sum(c.injected for c, *_ in calls),
        )
        latencies, turns, unmatched = match_replies([call for call, *_ in calls], args.turns)
        counters["unmatched_replies"] = unmatched
        profile = {
            "pid": os.getpid(),
            "started_at": started_at,
            "failures": failures.counts,
            "seconds": round(elapsed, 2),
            "cpu_percent": round(100 * (time.process_time() - cpu) / elapsed, 1),
            "rss_per_turn_kib": rss_samples,
            "tasks_per_turn": task_samples,
            "rss_end_kib": rss(),
            "peak_kib": resource.getrusage(resource.RUSAGE_SELF).ru_maxrss,
            "peak_queue": peak_queue,
        }
    await asyncio.sleep(0)
    counters["tasks_after_close"] = len(asyncio.all_tasks() - baseline)
    profile["rss_after_close_kib"] = rss()
    return profile, counters, latencies, turns


def match_replies(calls, turn_count):
    """Count at most one non-silent packet per call per response window."""
    latencies = []
    turns = [0] * turn_count
    unmatched = 0
    for call in calls:
        matched = set()
        for reply in call.replies:
            index = bisect_right(call.ends, reply) - 1
            if index < 0 or index in matched or reply - call.ends[index] > PAUSE * TICK:
                unmatched += 1
                continue
            matched.add(index)
            turns[index] += 1
            latencies.append(1000 * (reply - call.ends[index]))
    return latencies, turns, unmatched


def initialize(sync):
    global barrier
    barrier = sync


def worker(args):
    return uvloop.run(exercise(args))


def growth_check(samples):
    """Ignore warmup and compare three equal windows at steady turn boundaries."""
    width = len(samples) // 4
    if width < 5:
        return None
    windows = np.asarray(samples[-3 * width :]).reshape(3, width)
    first, middle, last = np.median(windows, axis=1)
    return {"delta": float(last - first), "rising": bool(first < middle < last)}


def summarize(args, results):
    """Combine independent worker measurements without averaging percentiles."""
    profiles, counts, samples, turns = zip(*results, strict=True)
    totals = {k: sum(c[k] for c in counts) for k in counts[0]}
    delays = [d for group in samples for d in group]
    distribution = (
        {f"p{q}": round(float(np.percentile(delays, q)), 1) for q in (50, 95, 99)} if delays else {}
    )
    expected = [args.calls] * args.turns
    replies = np.sum(turns, axis=0).tolist()
    failures = 2 * args.calls if args.faults else 0
    for profile in profiles:
        profile["rss_growth_kib"] = growth_check(profile.get("rss_per_turn_kib", []))
        profile["task_growth"] = growth_check(profile.get("tasks_per_turn", []))
        profile["suspected_leak"] = any(
            check and check["rising"] and check["delta"] > tolerance
            for check, tolerance in (
                (profile["rss_growth_kib"], 16 * 1024),
                (profile["task_growth"], 0),
            )
        )
    complete = (
        not any(profile["suspected_leak"] for profile in profiles)
        and (
            not getattr(args, "degraded", False)
            or (
                min(totals["dropped"], totals["delayed"], totals["duplicated"]) > 0
                and totals["rtp_sequence_gaps"] == totals["dropped"]
            )
        )
        and replies == expected
        and totals["sent"] == totals["received"]
        and totals["unmatched_replies"] == 0
        and totals["stt_disconnects"] == (args.calls if args.faults else 0)
        and totals["injected_failures"] == failures
        and totals["audio_ingress_failures"] == 0
        and totals["audio_discarded_chunks"] == 0
        and totals.get("tasks_after_close", 0) == 0
        and totals.get("pending_rtp_packets", 0) == 0
        and totals.get("playback_underruns", 0) == 0
        and totals.get("first_audio_samples", sum(expected)) == sum(expected)
    )
    return dict(
        **vars(args),
        **totals,
        profiles=profiles,
        replies_per_turn=replies,
        latency_ms=distribution,
        complete=complete,
    )


def merge_hosts(reports, calls):
    """Check synchronized Linux hosts without treating processes as machines."""
    if len(reports) < 2 or sum(r["calls"] for r in reports) != calls:
        raise ValueError("expected at least two hosts and the requested call count")
    first = reports[0]
    if not first.get("start_at") or len({r["host_id"] for r in reports}) != len(reports):
        raise ValueError("synchronized reports from distinct hosts required")
    for report in reports:
        if report.get("degraded") != first.get("degraded") or any(
            report[k] != first[k] for k in ("start_at", "turns", "faults", "audio_sha256")
        ):
            raise ValueError("incompatible benchmark runs")
        if len(report["profiles"]) != report["workers"] or any(
            abs(profile["started_at"] - first["start_at"]) > 0.25 for profile in report["profiles"]
        ):
            raise ValueError("missing worker or start outside tolerance")
    return {
        "calls": calls,
        "hosts": len(reports),
        "workers": sum(r["workers"] for r in reports),
        "replies_per_turn": np.sum([r["replies_per_turn"] for r in reports], axis=0).tolist(),
        "host_latency_ms": {r["host_id"]: r["latency_ms"] for r in reports},
        "rtp_playout_gaps": sum(r["rtp_playout_gaps"] for r in reports),
        "complete": all(r["complete"] for r in reports),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--calls", type=int, required=True)
    parser.add_argument("--workers", type=int, default=1)
    parser.add_argument("--turns", type=int, default=2)
    parser.add_argument("--faults", action="store_true")
    parser.add_argument(
        "--degraded", action="store_true", help="Inject loss, delay and duplication"
    )
    parser.add_argument("--start-at", type=int, help="shared Unix start second")
    parser.add_argument("--merge", nargs="+", type=Path, help="synchronized host reports")
    args = parser.parse_args()
    if args.merge:
        try:
            combined = merge_hosts(
                [json.loads(path.read_text()) for path in args.merge], args.calls
            )
        except (KeyError, TypeError, ValueError, OSError) as error:
            parser.error(str(error))
        print(json.dumps(combined))
        raise SystemExit(0 if combined["complete"] else 1)
    if args.start_at is not None and args.start_at <= time.time():
        parser.error("choose a future start time")
    if min(args.calls, args.workers, args.turns) < 1 or args.calls % args.workers:
        parser.error("positive counts and equal call distribution required")
    if args.faults and args.turns < 4:
        parser.error("fault simulation requires at least four turns")
    ctx = multiprocessing.get_context("spawn")
    with ProcessPoolExecutor(
        args.workers, mp_context=ctx, initializer=initialize, initargs=(ctx.Barrier(args.workers),)
    ) as pool:
        results = list(pool.map(worker, [args] * args.workers))
    report = summarize(args, results)
    if args.start_at:
        boot = Path("/proc/sys/kernel/random/boot_id").read_bytes()
        report["host_id"] = hashlib.sha256(str(args.start_at).encode() + boot).hexdigest()[:24]
        report["audio_sha256"] = hashlib.sha256(
            Path(os.environ["VOICE_TEST_PCMU"]).read_bytes()
        ).hexdigest()
    print(json.dumps(report))
    if not report["complete"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
