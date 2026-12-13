# External voice actions

An action is one named operation on an operator-registered HTTPS endpoint. A
connector can use the call ID to look up an existing record in its own system.
This version accepts only the empty argument object. It never sends a transcript,
phone number, model-generated request body or provider credentials to a connector.
The model receives a state and, after dispatch, a receipt ID. Connector response
bodies stay outside the model context.

## Enable a regional deployment

1. Apply migrations 001 through 026 in order to a fresh database. Deploy the Go API and Python worker
   together using the generated runtime protobuf bindings. The local call status
   tool works with no external registry.
2. Create a JSON array in a private file outside the repository. Use a distinct
   randomly generated signing secret of at least 32 bytes per endpoint. The
   placeholder below deliberately fails validation.

```json
[
  {
    "organization_id": "81a94e1d-d54f-4141-8bed-af05f96802b5",
    "name": "ext_request_callback",
    "description": "Request one support callback for the current call.",
    "region": "eu-west-1",
    "url": "https://support.example.org/kegryn/callback",
    "secret": "replace-before-use"
  }
]
```

3. Set ACTION_REGISTRY_FILE to the absolute file path and ACTION_DATA_REGION
   to the deployment region, then include `-f deploy/compose/actions.yaml`
   after the base Compose file. Only the Go server mounts this registry. Use
   matching settings on every replica. Reload by restarting the server. Keep
   the same control-plane instance for authorization and execution because
   grant signing keys are process-local.
4. Send `{"mode":"approval"}` to `PUT /v1/agents/{agent}/actions/{name}`.
   Start a new call and check `GET /v1/actions/approvals`. Within 30 seconds,
   an owner or administrator can send `{"approved":true}` or `{"approved":false}`
   to `POST /v1/actions/approvals/{invocation}`. Only the first decision counts.
   Approval permits a fresh ten-second grant. Confirm the outcome in the call
   receipts. Automatic mode skips human review. Disabling or replacing a grant
   blocks further dispatch on its original binding.

Action names begin with `ext_` followed by a lowercase letter and up to 47
lowercase letters, digits or underscores. Each endpoint must use HTTPS without
URL credentials, query parameters or fragments. Redirects are disabled. Review
endpoint ownership, processing location, network egress and descriptions before
registration. A URL, description or region change invalidates the binding.
Secret rotation alone preserves permissions.

### Residency boundary

The first grant pins the organization's action policy and audit access to
ACTION_DATA_REGION. Startup rejects connectors whose declared region differs
from that deployment. A conflicting deployment cannot read the action API or
issue a matching replacement binding. Keep the region configured even when
removing the last connector. Region changes require an operator-managed data
migration. Provision a separate regional database, backups and network policy
for each regional stack. Region labels cannot verify the physical location of
a remote endpoint. Speech, model, recording and telemetry providers retain
their own placement and retention settings. Audit downloads leave the server
and must be handled under the organization's export policy.

## Connector protocol

Go sends one POST with JSON string fields `action`, `organization_id`,
`invocation_id`, `agent_id`, `call_id` and `issued_at` (UTC RFC 3339).
Verify X-Kegryn-Signature as the lowercase hex HMAC-SHA256 over the exact body
using the UTF-8 secret. Compare in constant time. Reject stale timestamps and
unexpected organization or action identities. Require Idempotency-Key to equal
invocation_id and persist that identity atomically with the business operation.
A new model task has a new ID. Apply domain-specific duplicate protection too.

Return 200, 201 or 204 only after confirmed completion. Codes 400, 401, 403,
404 and 422 indicate definitive rejection. Other responses, including 202,
timeouts and transport failures, are recorded as unknown. Go limits dispatch
to four seconds. No automatic retry occurs. Reconcile unknown outcomes with
the connector using the invocation ID. Revocation cannot reverse committed
work. Recovery expires unused grants, denies abandoned requests and marks
stranded executions unknown after 30 seconds.

## Authenticated API

Use the Go API prefix `/v1` with a signed user identity assertion from a trusted
backend and the `X-Organization-ID` header. Organization bearer tokens cannot
access these routes.
Read access requires membership. Writes require an owner or administrator.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | /agents/{agent}/actions | Regional action catalog and effective modes |
| PUT | /agents/{agent}/actions/{name} | JSON mode of disabled, approval or automatic |
| GET | /sessions/{session}/actions/{name}/simulate | Live policy decision without a grant, dispatch or audit mutation |
| GET | /actions/approvals | Up to 100 pending requests ordered by expiry |
| POST | /actions/approvals/{invocation} | JSON approved boolean, first valid decision wins |
| GET | /calls/{call}/actions/timeline | Ordered invocation and review events |
| GET | /calls/{call}/actions/receipts | Latest recorded event per invocation |
| GET | /actions/audit.ndjson | Organization-wide permission changes, invocation states and reviewer IDs |

Reports include up to 1,000 events per page. Pass `?after=` with the last
sequence to continue. Export pages reflect committed events at read time.
For an archival snapshot, use a quiet interval or reconcile overlapping pages
by sequence. Events begin with migration 026. The export contains identifiers
and timestamps, excludes secrets and raw arguments, and is not a signed archive.
