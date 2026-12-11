# Go integrations

These packages are protocol and provider adapters. They own connection setup, wire
formats, request validation, provider errors, and resource cleanup. They do not own
call orchestration, tenant policy, persistence workflows, or runtime authorization.

## Kegryn infrastructure

| Integration | Responsibility |
| --- | --- |
| `coturn` | Issue short-lived TURN REST credentials and expose ICE endpoints |
| `opensips` | SIP signalling, trunk routing, origination, inbound event delivery, dialog lifecycle and hangup |
| `rtpengine` | SDP offer/answer rewriting and media-session query/delete |
| `nats` | NATS JetStream streams, publishing and durable consumption |
| `valkey` | Ephemeral coordination, cache, rate limits and media leases |
| `postgres` | PostgreSQL pool and transaction boundary; application SQL remains in sqlc |
| `s3` | Customer-provided S3-compatible recording storage via AWS SDK for Go v2 |

Paddle and Reloop are provider integrations and should remain separate packages
when their API contracts and webhook verification are implemented. They must not
be represented by generic placeholder clients.

Better Auth manages browser sessions in the Next.js Console. Go verifies the
BFF identity assertion and resolves organization permissions.

## Call direction

Inbound and outbound calls share the same call domain and media lifecycle but
enter through different signalling paths:

- Inbound: carrier SIP request -> OpenSIPS ingress/routing -> call admission and
  live-call state -> RTPengine media negotiation -> runtime handoff.
- Outbound: authorized call request -> trunk/endpoint selection -> OpenSIPS
  origination -> SIP response/dialog events -> RTPengine media negotiation ->
  runtime handoff.

Call services coordinate these adapters. They must verify live call state before
issuing any ephemeral, single-task tool credential. No integration package may
persist or expose standing tool credentials.
