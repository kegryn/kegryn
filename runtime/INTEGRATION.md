# Runtime integration delivery

This is an incremental implementation plan, not a claim of production readiness.

## Acceptance criteria

- [ ] Go hosts a private mTLS ControlPlaneService with role-specific workload authentication, bounded requests and graceful shutdown. Extend managed PKI for the reverse direction; probe credentials must not authorize tools.
- [ ] Typed StartSession and StopSession RPCs connect persisted session state to Python Runtime.create_session and close_session. Retries are idempotent and stale generations rejected.
- [ ] Load immutable organization-scoped agent versions on demand; compose approved BYOM adapters and isolate provider credentials from tools.
- [ ] Negotiate a bidirectional RTP media leg, bind it to the session, handle codecs, jitter, pacing and interruption; demonstrate a real call through STT, privacy, LLM, authorized tools and TTS.
- [ ] Authorize against authoritative fresh call state, workload identity, agent-tool binding and session generation. Bind canonical argument digest and issue short-lived single-task capability. Atomically consume at gateway, recheck state and audit outcomes; deny on uncertainty.
- [ ] Reconcile dropped calls, expired leases, stale generations, retries, runtime restarts and orphaned sessions. Validate concurrency, failure and soak behavior.

## Constraints

Preserve BYOC/BYOM/BYOS and the canonical Python pipeline. No plaintext control transport, no direct Python access to control-plane databases, no raw media on JetStream. Keep readiness false until actual dependencies are available. Never treat a successful TLS handshake as proof of voice readiness.

## Delivery order

Implement reverse-direction PKI and transport first, then session persistence and lifecycle, agent composition, media, authorization/gateway and recovery. Each increment requires regression tests. Use fake providers for deterministic integration tests and separately validate live carrier/provider acceptance. No live-call or carrier-grade claim without operational evidence.
