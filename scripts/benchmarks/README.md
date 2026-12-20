# Voice reliability exercises

Run from the repository root. Record the commit, topology, start and end times,
resource limits, call counts and failures. Use a dedicated test environment.
These drills do not certify carrier capacity.

## SIP and RTP

Use SIPp 3.7.3 with RTP streaming, Bash and Python 3. Start the local receiver
in a separate terminal. It exits after 100 calls.

```sh
sipp -sn uas -i 127.0.0.1 -p 5090 -mi 127.0.0.1 -mp 33000 -rtp_echo -m 100 -timeout 60s
```

```sh
CALLS=100 CPS=10 CONCURRENT=25 scripts/benchmarks/load.sh
```

Expect 100 successful dialogs with no failed calls and 10,000 packets on
the receiver's first echo stream. Each dialog sends two seconds of synthetic
8 kHz PCMU at 20 ms per packet. The sender starts its media range at 32000.
SIPp exits on signaling failures. Check media independently on the receiver.

For a dedicated Kegryn test trunk, set TARGET to the OpenSIPS IPv4 host:port,
LOCAL_IP to a reachable local IPv4 address, and NUMBER to a provisioned test
number. Use an authorized source address and synthetic providers. Start with
one call and check runtime RTP accepted packets, playout gaps, session cleanup
and usage before increasing the rate. The script stops after 300 seconds.
Loopback echo totals do not apply to an agent answering a call.

## Continuous loopback voice benchmark

Use Linux, the runtime development environment, generated bindings and the
pinned dual-rate Silero model. This test runs local UDP media legs and real
Silero and Presidio instances. It creates runtime sessions directly, bypassing
SIP, Go admission, lease renewal, billing and external services. No provider
keys are needed. Use one synthetic utterance with no internal turn breaks.

```sh
export PYTHONPATH=. OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1
export SILERO_VAD_FILE=/path/to/silero_vad.onnx
export VOICE_TEST_PCMU=/tmp/kegryn-speech.pcmu
ffmpeg -loglevel error -f lavfi \
  -i "flite=text='Hello there. Can you tell me the time please?':voice=kal" \
  -ar 8000 -ac 1 -f mulaw "$VOICE_TEST_PCMU"
benchmark() {
  RUNTIME_MAX_SESSIONS=50 runtime/.venv/bin/python scripts/benchmarks/voice_benchmark.py "$@"
}
for calls in 2 10 32 50; do benchmark --calls "$calls"; done
benchmark --calls 250 --workers 5
benchmark --calls 2 --turns 4 --faults
benchmark --calls 10 --turns 4 --degraded
benchmark --calls 10 --turns 60
```

The test-only capacity override permits 50 sessions per worker. The default
worker limit is 32. Processes synchronize after initialization and send every
call the same speech at the same time. Each cycle sends the recording through
the last packet with absolute PCM amplitude above 300, followed by two seconds
of continuous PCMU silence. Increase `--turns` for a longer soak. The example
fixture takes about 5.18 seconds per turn. Workers record CPU time as a
percentage of one core, sampled resident memory in KiB at turn boundaries,
Linux peak RSS and sampled maximum input queue depth. The generator shares
each worker's event loop and CPU. A late tick is over 20 ms behind schedule.

Latency runs from sending the last speech packet to receiving the first
non-silent response packet over loopback. The simulated providers wait 50 ms
at STT completion, 100 ms for text generation and 50 ms for synthesis. Each
reply is one packet. Percentiles pool individual replies received within
the two-second pause. Always inspect reply counts and unmatched responses
alongside latency. Replies are matched by time window. Under extreme overload,
a reply can slip into the next window. Repeat with `--turns 1` to remove this
ambiguity. Playout gap counts include synthetic silence during the final drain.

Each run prints one JSON report and exits with status 1 if packets or replies
are missing, replies fall outside their windows, or unexpected ingress
errors or discards occur. Inspect `late_ticks` and `event_loop_stalls` even
when `complete` is true. Completion is a delivery check, not a latency SLO.

Fault mode disconnects the first STT stream before a transcript, fails the
second generation and fails synthesis on the third turn. Each failure occurs once
before any output. Require exactly one reply on every turn, with no discarded audio.

Degraded mode drops packet 40, duplicates packet 61 and delays packets
7, 32, 57 and 82 by 45 ms in each zero-based block of 100 input packets.
The pattern restarts each turn. The report counts unique transmitted packets
and requires the sequence gaps to match the intentional drops. This exercises
the inbound jitter buffer on loopback. It does not emulate WAN congestion.

Playback underruns, buffered packets or new asyncio tasks still pending after
shutdown fail the run. With at least 20 turns, the benchmark compares median
RSS and task counts over the last three equal quarters of the samples. Three
strictly increasing medians with over 16 MiB of RSS growth or any task growth
flag a suspected leak and fail the run. Short runs report null growth checks.
Inspect raw samples for slower growth and repeat with a longer soak before
drawing conclusions. For about one hour with the example fixture use 700 turns.

## Synchronized capacity checks

On five clock-synchronized Linux hosts use the same build, model, recording
and future Unix second in `START`. Allow time for all workers to initialize.
Run the first command on each host, collecting the resulting reports under
distinct filenames. Run the second on the machine collecting the reports.

```sh
benchmark --calls 50 --turns 700 --start-at "$START" > host-1.json
benchmark --calls 250 --merge host-{1,2,3,4,5}.json
```

This sends about an hour of continuous audio per call. The merge checks
the fixture digest, turn count, fault mode, start times within 250 ms of
the target and distinct run-scoped Linux boot ID hashes. Verify host inventory
separately since virtualized boot IDs can differ on one physical machine.
Review each host's latency, memory trend and failures independently.
These are synchronized loopback loads. They bypass Go placement, admission,
cross-host media transport and external providers.

## Worker pressure

Go ranks eligible workers by projected session utilization plus CPU usage
as a fraction of the worker's CPU budget. Python samples once per second.
New starts pause at 90% CPU, 75% aggregate audio queue occupancy, a 100 ms
sampling delay or a privacy timeout. Admission resumes after three consecutive
samples below 70% CPU, 25% occupancy and 50 ms delay with no new timeout.
Existing sessions and idempotent retries remain available. Monitor
`runtime_cpu_percent`, `runtime_admission_paused` and
`runtime_privacy_timeouts_total`. Linux cgroup v2 CPU usage includes other
processes in the same group. Without it the worker samples process CPU.

## Live conversation latency

The opt-in live test sends the WAV recording to Deepgram and uses OpenAI for
generation and speech synthesis. Use an authorized synthetic single-turn
recording and staging provider credentials. These requests can incur charges.
Set `KEGRYN_ACCEPTANCE_WAV` to a 16 kHz mono PCM16 WAV ending with at least
500 ms of silence, `KEGRYN_SILERO_MODEL` to the pinned model, and configure
`DEEPGRAM_API_KEY`, `OPENAI_API_KEY`, `KEGRYN_OPENAI_LLM_MODEL` and
`KEGRYN_OPENAI_TTS_MODEL`.

```sh
runtime/.venv/bin/python -m pytest -s -rs runtime/tests/test_live_provider_acceptance.py
```

The test paces input at 20 ms and measures from the last speech chunk to
the first nonzero synthesized frame after privacy processing. This includes
provider waits and excludes carrier transport and RTP playout.

## Worker soak

Use the Python runtime environment with generated bindings. Sample a running
Linux worker from its PID namespace, or start the synthetic text workload
below. The synthetic workload opens and closes one session at a time with
ten turns each. It exercises history eviction without network provider calls.
For media and model profiling use an actual worker with the staging workload.

```sh
PYTHONPATH=. SOAK_SECONDS=86520 runtime/.venv/bin/python scripts/benchmarks/soak.py &
worker=$!
python3 scripts/benchmarks/worker_profile.py "$worker" --seconds 86400 --interval 10 > worker.csv
wait "$worker"
```

CPU percent is per core. Compare RSS, descriptors and threads at equal
concurrency after warm-up and again after calls drain. Investigate sustained
growth over repeated cycles. With the observability overlay, compare
process_cpu_seconds_total and process_resident_memory_bytes against
runtime_event_loop_lag_seconds. The warning fires when five-minute p95
exceeds 100 ms for five minutes. The existing stall alert checks sample count.

## Admission, draining and recovery

- Bring up a replacement worker before signaling the old one. Send SIGTERM
  during an active call. Check `draining=true` and `NOT_SERVING`, route a
  new call to the replacement and hang up the original. Lease renewal and stop
  RPCs stay available for up to 60 seconds. Remaining calls close after the
  deadline. Compose allows 90 seconds including gRPC and resource cleanup.
- STT queue writes wait up to 5 seconds and finalization up to 10 seconds.
  LLM and TTS streams allow 15 seconds between provider events, excluding
  downstream processing. Nonstreaming generation and synthesis allow 30 seconds.
  Only a tool-free LLM first-event deadline permits one retry after 100 ms.
  A retry may incur provider costs. Partial streams and tool calls are never
  automatically replayed. Check runtime_provider_requests_total for errors.
- With OTLP tracing enabled, follow a sampled StartSession trace from Go
  through Python processor spans and back to control RPCs. Check the trace ID
  across the asynchronous media handoff. Audio packet spans are suppressed.
- Run `scripts/database/recovery.sh` as a non-root user with PostgreSQL
  server and client tools on PATH. The script creates an isolated socket-only
  cluster under /tmp, loads the outbox migration and a synthetic receipt,
  takes a logical dump, stops the cluster abruptly and restarts it. It verifies
  the original and a fresh restore before and after event replay. A successful
  drill exits zero. This covers outbox crash recovery and logical restore.
  Full backup recovery, replica promotion and production RPO/RTO require
  separate staging exercises.
