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
CALLS=100 CPS=10 CONCURRENT=25 deploy/reliability/load.sh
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

## Worker soak

Use the Python runtime environment with generated bindings. Sample a running
Linux worker from its PID namespace, or start the synthetic text workload
below. The synthetic workload opens and closes one session at a time with
ten turns each. It exercises history eviction without network provider calls.
For media and model profiling use an actual worker with the staging workload.

```sh
PYTHONPATH=. SOAK_SECONDS=86520 runtime/.venv/bin/python deploy/reliability/soak.py &
worker=$!
python3 deploy/reliability/worker_profile.py "$worker" --seconds 86400 --interval 10 > worker.csv
wait "$worker"
```

CPU percent is per core. Compare RSS, descriptors and threads at equal
concurrency after warm-up and again after calls drain. Investigate sustained
growth over repeated cycles. With the observability overlay, compare
process_cpu_seconds_total and process_resident_memory_bytes against
runtime_event_loop_lag_seconds. The warning fires when five-minute p95
exceeds 100 ms for five minutes. The existing stall alert checks sample count.

## Admission, draining and recovery

- Set RUNTIME_ORG_MAX_SESSIONS identically on every Go instance. Default 128
  concurrent starting, active or stopping sessions per organization across
  workers. The PostgreSQL check uses READ COMMITTED and a transaction-scoped
  lock per organization. RUNTIME_MAX_SESSIONS independently limits each worker.
- Bring up a replacement worker before signaling the old one. Send SIGTERM
  during an active call. Check zero advertised slots and NOT_SERVING, route a
  new call to the replacement and hang up the original. Lease renewal and stop
  RPCs stay available for up to 60 seconds. Remaining calls close after the
  deadline. Compose allows 90 seconds including gRPC and resource cleanup.
- STT queue writes wait up to 5 seconds and finalization up to 10 seconds.
  LLM and TTS streams allow 15 seconds between provider events, excluding
  downstream processing. Nonstreaming generation and synthesis allow 30 seconds.
  Only a tool-free LLM first-event deadline permits one retry after 100 ms.
  A retry may incur provider costs. Partial streams and actions are never
  automatically replayed. Check runtime_provider_requests_total for errors.
- With OTLP tracing enabled, follow a sampled StartSession trace from Go
  through Python processor spans and back to control RPCs. Check the trace ID
  across the asynchronous media handoff. Audio packet spans are suppressed.
- Run `deploy/reliability/recovery.sh` as a non-root user with PostgreSQL
  server and client tools on PATH. The script creates an isolated socket-only
  cluster under /tmp, loads the outbox migration and a synthetic receipt,
  takes a logical dump, stops the cluster abruptly and restarts it. It verifies
  the original and a fresh restore before and after event replay. A successful
  drill exits zero. This covers outbox crash recovery and logical restore.
  Full backup recovery, replica promotion and production RPO/RTO require
  separate staging exercises.
