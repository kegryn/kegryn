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

Mutable configuration: name, host, port, transport, direction, codecs, inbound_enabled and status. At least one field required. Carrier reassignment is an open decision.

### Register phone number

`POST /v1/numbers`

```json
{
  "trunk_id": "22222222-2222-4222-8222-222222222222",
  "number": "+12025550123",
  "country": "US"
}
```

Illustrative target payload; exact phone number field names and required properties remain subject to the phone number contract audit. Registration associates an existing authorized number with a trunk, not a number purchase. Derive carrier ownership through the trunk rather than duplicating carrier_id. Validate organization ownership and direction compatibility.

## Field decisions

| Field | Proposed decision |
| --- | --- |
| carrier_id | Add to trunk creation and response. |
| name | Keep; required on creation. |
| host, port, transport | Move from endpoint to trunk. |
| direction, codecs, inbound_enabled | Keep; optional. |
| inbound_auth_method, inbound_credential, outbound_credential | Configure through dedicated authentication endpoints. |
| status | Update only; predictable initial state. |
| max_cps, max_concurrent_calls | Remove from public configuration; audit enforcement before removing persistence. |
| supports_fax, supports_video | Remove after dependency audit. |
| endpoint priority, weight and health metadata | Review trunk-level routing and health ownership before migration. |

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

Configure authorized source CIDRs before enabling IP-authenticated inbound traffic.

## Response contract

Retain identity, parent association, customer configuration, status, non-secret authentication metadata and timestamps. Remove fax/video flags. Decide whether capacity metadata belongs in the response after auditing enforcement.

## Capacity and routing

Open decision: determine whether trunk-level CPS and concurrency limits protect carrier capacity independently of organization entitlements. Preserve enforcement until a safe replacement or removal is justified.

Audit endpoint priority, weighted selection, health checks, cooldowns, fallback trunks and number routing. Existing multi-endpoint trunks may require multiple new trunks and explicit routing relationships. Define a migration that preserves credentials, number associations and historical call references without silently selecting a different destination.

## Implementation checklist

- [ ] Audit dependencies across server, database, runtime, events, console and API clients.
- [ ] Define carrier ownership, lifecycle and deletion constraints.
- [ ] Resolve endpoint-to-trunk migration and routing semantics.
- [ ] Remove fax and video capabilities safely.
- [ ] Separate authentication from trunk creation and consolidate source IP configuration into inbound authentication.
- [ ] Resolve trunk-level capacity enforcement.
- [ ] Simplify request and response models.
- [ ] Align database migrations, SQL queries, generated bindings, server and console.
- [ ] Align standalone OpenAPI and developer guides.
- [ ] Verify migrations, admission, authentication and API regression tests.
