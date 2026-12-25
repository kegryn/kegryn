# Carrier, trunk and phone number API refinement

## Status

Agreed resource hierarchy; proposed field contracts and migration design. No runtime changes in this notes PR.

## Resource hierarchy

```text
Carrier
└── Trunk
    └── Phone numbers
```

A carrier represents customer-managed telephony infrastructure or a provider account. A carrier can own multiple trunks. Each trunk belongs to one carrier and represents one SIP connection with its own host, port, transport, direction, codecs, authentication, source IP restrictions and health state. Phone numbers are associated with trunks.

Replace the public trunk endpoint resource with first-class trunks. Preserve existing routing, health monitoring and failover semantics through a trunk-level routing design before removing endpoint persistence.

## Proposed request contracts

### Create carrier

`POST /v1/carriers`

```json
{
  "name": "Example carrier"
}
```

Name is required. Carrier identity and timestamps are server-managed.

### Create trunk

`POST /v1/trunks`

```json
{
  "carrier_id": "11111111-1111-4111-8111-111111111111",
  "name": "Production",
  "host": "sip.example.com",
  "port": 5060,
  "transport": "udp",
  "direction": "bidirectional",
  "codecs": ["PCMU", "PCMA"],
  "inbound_enabled": false
}
```

| Field | Required | Proposed default |
| --- | --- | --- |
| carrier_id | Yes | None |
| name | Yes | None |
| host | Yes | None |
| port | No | 5060 |
| transport | No | udp |
| direction | No | bidirectional |
| codecs | No | PCMU, PCMA |
| inbound_enabled | No | false |

Minimal request:

```json
{
  "carrier_id": "11111111-1111-4111-8111-111111111111",
  "name": "Production",
  "host": "sip.example.com"
}
```

Initial status: active. Initial inbound authentication: ip. Initial outbound authentication: none. Validate carrier ownership within the organization. Review inbound-only connectivity requirements and transport-specific port defaults before finalizing.

### Update trunk

`PATCH /v1/trunks/{trunk_id}`

```json
{
  "name": "Production secondary",
  "status": "disabled"
}
```

Mutable configuration: name, host, port, transport, direction, codecs, inbound_enabled and status. At least one field required. Carrier reassignment is an open decision. Reject a direction change to outbound-only with `409 Conflict` while any phone numbers remain attached. Require the caller to move or detach those numbers first. Check the invariant in the same transaction as direction changes and number assignments.

### Register phone number

`POST /v1/numbers`

```json
{
  "trunk_id": "22222222-2222-4222-8222-222222222222",
  "number": "+12025550123",
  "country_code": "US"
}
```

Illustrative target payload; exact phone number field names and required properties remain subject to the phone number contract audit. Use the current `country_code` field name. Existing clients can register without a trunk and attach it later, and can set `voice_enabled`. Preserve those behaviors unless the phone number audit establishes a versioned change. Registration associates an existing authorized number with a trunk. Derive carrier ownership through the trunk rather than duplicating carrier_id. Validate organization ownership and direction compatibility.

## Field decisions

| Field | Proposed decision |
| --- | --- |
| carrier_id | Add to trunk creation and response. |
| name | Keep; required on creation. |
| host, port, transport | Move from endpoint to trunk. |
| direction, codecs, inbound_enabled | Keep; optional. |
| inbound_auth_method, inbound_credential, outbound_credential | Configure through dedicated authentication endpoints. |
| status | Update only; predictable initial state. |
| max_cps, max_concurrent_calls | Remove completely; migrate necessary capacity enforcement to platform policies and organization entitlements. |
| supports_fax, supports_video | Remove completely. |
| endpoint priority, weight and health metadata | Review trunk-level routing and health ownership before migration. |

## Fields removed completely

Remove `max_cps`, `max_concurrent_calls`, `supports_fax` and `supports_video` across database persistence, generated bindings, server models, runtime configuration, events, console and public API contracts. Do not retain hidden per-trunk equivalents of these obsolete configuration fields. Audit dependencies and migrate required capacity enforcement before removal.

Authentication fields and source IP restrictions are relocated, not eliminated. Endpoint connectivity moves to trunks; routing and health semantics require a migration design before endpoint persistence can be removed.

## Authentication

Preserve dedicated inbound and outbound authentication endpoints, credential encryption, digest generation and source IP restrictions. Never expose secrets in responses. Review inbound enablement prerequisites.

`PUT /v1/trunks/{trunk_id}/outbound-auth`

```json
{
  "method": "digest",
  "username": "example-user",
  "realm": "sip.example.com",
  "secret": "YOUR_CARRIER_SECRET"
}
```

`PUT /v1/trunks/{trunk_id}/inbound-auth`

```json
{
  "method": "ip",
  "source_ips": [
    "192.0.2.10/32",
    "198.51.100.0/24"
  ]
}
```

### Source IP configuration

Agreed: manage source IP restrictions as part of inbound authentication, not as an independent public resource.

- Replace the entire authentication configuration atomically.
- Accept IPv4 and IPv6 CIDRs; normalize and deduplicate entries.
- Require at least one CIDR for IP authentication; reject an empty array.
- Never interpret an empty allowlist as authorization for all traffic.
- Preserve source IP enforcement and existing credential security.
- Keep source IP persistence internal; the existing table may remain.
- Remove GET and POST `/v1/trunks/{trunk_id}/source-ips` and DELETE `/v1/trunks/{trunk_id}/source-ips/{source_ip_id}` in the implementation PR.
- Whether source IP restrictions may supplement digest authentication remains open.

Provision inbound traffic in this order: create the trunk with inbound disabled, configure inbound authentication, then enable inbound. Both `PATCH /v1/trunks/{trunk_id}` and `PUT /v1/trunks/{trunk_id}/inbound-auth` must validate the resulting state under the same per-trunk transaction lock. Reject transitions that leave enabled inbound without valid authentication with `409 Conflict`.

Expose the current method and complete normalized CIDR list through `GET /v1/trunks/{trunk_id}/inbound-auth`, with credential secrets excluded. Use a configuration revision and `If-Match` to protect read-modify-write updates once the compatibility window ends. Reject stale revisions with `412 Precondition Failed`.

## Response contract

Retain identity, parent association, customer configuration, status, non-secret authentication metadata and timestamps. Exclude fax/video flags and trunk-specific capacity fields.

## Capacity and routing

Agreed removal of trunk-level max_cps and max_concurrent_calls configuration. Audit existing carrier capacity protections and migrate necessary enforcement to platform capacity policies or organization entitlements before dropping the fields. Do not silently weaken admission controls. The replacement enforcement design remains open.

Audit endpoint priority, weight as a deterministic tie-breaker, health checks, cooldowns, fallback trunks and number routing. Existing multi-endpoint trunks may require multiple new trunks and explicit routing relationships. Define a migration that preserves credentials, number associations and historical call references without silently selecting a different destination.

### Routing and API cutover

- Keep existing trunk IDs resolvable for outbound calls. A migrated trunk with multiple endpoints needs an explicit mapping to its full destination set. Preserve the current eligibility filters and order by priority ascending, weight descending, then creation time ascending. Preserve the existing entitlement check and pre-dial behavior for caller-provided fallback trunks.
- Backfill and verify destination mappings before switching reads. Verify selected destinations for healthy, unhealthy and disabled endpoints, and confirm number assignments and historical call references still resolve. Retain the old persistence until routing parity is verified and the rollback window has closed.
- Ship inbound authentication read and replace operations before retiring the source-IP routes. During the compatibility window, legacy source-IP mutations and authentication replacements must share the same transaction lock and advance the same configuration revision. Migrate the console and documented clients before retiring legacy writes.
- Keep the legacy endpoint API available until callers have a supported way to manage equivalent multi-destination routing. Announce retirement before removing it. The public shape of those routing relationships and the length of the compatibility window remain open.

## Implementation checklist

- [ ] Audit dependencies across server, database, runtime, events, console and API clients.
- [ ] Define carrier ownership, lifecycle and deletion constraints.
- [ ] Resolve endpoint-to-trunk migration and routing semantics.
- [ ] Remove fax/video and trunk-specific capacity configuration fields completely across all layers.
- [ ] Separate authentication from trunk creation and consolidate source IP configuration into inbound authentication.
- [ ] Migrate necessary trunk-level capacity enforcement before dropping obsolete fields.
- [ ] Simplify request and response models.
- [ ] Align database migrations, SQL queries, generated bindings, server and console.
- [ ] Align standalone OpenAPI and developer guides.
- [ ] Verify migrations, admission, authentication and API regression tests.
