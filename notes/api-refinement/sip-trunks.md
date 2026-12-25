# SIP trunk API refinement

## Status

Proposed design. No runtime changes in this notes PR.

## Field decisions

| Field | Proposed decision |
| --- | --- |
| `name` | Keep; required on creation. |
| `direction` | Keep; optional. |
| `codecs` | Keep; optional. |
| `inbound_enabled` | Keep; optional. |
| `inbound_auth_method` | Move to dedicated authentication endpoint. |
| `inbound_credential` | Move to dedicated authentication endpoint. |
| `outbound_credential` | Move to dedicated authentication endpoint. |
| `status` | Update only; predictable initial state. |
| `max_cps` | Remove from public configuration; verify carrier-specific enforcement before removing persistence. |
| `max_concurrent_calls` | Remove from public configuration; verify trunk-specific enforcement before removing persistence. |
| `supports_fax` | Remove after dependency audit. |
| `supports_video` | Remove after dependency audit. |

## Proposed request contracts

`POST /v1/trunks`

```json
{
  "name": "Production SIP trunk"
}
```

Optional creation fields: `direction`, `codecs`, `inbound_enabled`.

`PATCH /v1/trunks/{trunk_id}` accepts those fields plus `status`; all optional, at least one required.

## Authentication

Preserve dedicated inbound and outbound authentication endpoints, credential encryption, digest generation and source IP restrictions. Never expose secrets in responses. Review inbound enablement prerequisites.

## Response contract

Retain identity, customer configuration, status, non-secret authentication metadata and timestamps. Remove fax/video flags. Decide whether capacity metadata belongs in the response after auditing enforcement.

## Capacity enforcement

Open decision: determine whether trunk-level CPS and concurrency limits protect carrier capacity independently of organization entitlements. Preserve enforcement until a safe replacement or removal is justified.

## Implementation checklist

- [ ] Audit dependencies across server, database, runtime, events, console and API clients.
- [ ] Remove fax and video capabilities safely.
- [ ] Separate authentication from trunk creation.
- [ ] Resolve trunk-level capacity enforcement.
- [ ] Simplify request and response models.
- [ ] Align database migrations, SQL queries, generated bindings, server and console.
- [ ] Align standalone OpenAPI and developer guides.
- [ ] Verify migrations, admission, authentication and API regression tests.
