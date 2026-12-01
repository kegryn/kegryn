# Runtime Operations

## Container build

Build from the repository root so Docker can access both the runtime project
and shared Protocol Buffers definitions:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

The runtime container listens on the private control-plane gRPC port
configured by the service. The current documented port is `8090`; the listener
is intended for the dedicated internal network, not direct public exposure.

## Runtime process and event loop

The runtime uses the standard asyncio programming interface. On supported
platforms the service entrypoint uses uvloop as its event-loop implementation;
Windows uses the standard asyncio implementation. Reusable runtime modules
must not configure a process-wide event loop during import.

## Configuration and readiness

The current service exposes a gRPC health service and a runtime status RPC.
The service is still a transport foundation: it reports runtime and media
bridge as not configured until full agent/provider/pipeline composition and
the RTPengine media bridge are wired into the process.

Do not interpret a healthy gRPC listener as proof that voice-call execution is
ready. Deployment readiness must eventually reflect the actual runtime and
media-bridge dependencies.

The current listener uses plaintext gRPC on an isolated internal network.
Do not expose it to untrusted networks; mutual TLS is required before doing so.

## Logging and privacy

Use structured logs with session and operation context where appropriate.
Never log raw audio or transcript contents. Ingress processing failures should
be observable without exposing user content. Transcript privacy processing is
a defense-in-depth stage, not a guarantee that every sensitive value is
detected.

Tool execution must independently authorize operations, validate destinations,
and restrict network egress. Transcript PII detection does not prevent SSRF or
data exfiltration.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Container is healthy but calls do not execute | Runtime status, agent/provider composition, and media-bridge wiring |
| Audio is missing from a turn | Ingress diagnostics, frame sequence, and turn-control ordering |
| Duplicate or rejected frames | Concurrent sequence allocation for audio and control producers |
| Session work continues after worker failure | Active lane and operation cancellation/awaiting |
| Privacy stage fails | Privacy configuration, recognizer/model availability, and error handling |

## Operational evidence

Before production readiness, define supported deployment profiles and validate
resource bounds, latency, error rates, concurrent sessions, queue saturation,
reconnect behavior, and graceful shutdown with load and soak tests.
