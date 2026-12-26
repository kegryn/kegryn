# Tool platform v1 (proposed)

Stacked on Knowledge PR #179. This specification is the first reviewable increment; it does not enable customer tools.

## Trust boundaries

The model supplies business arguments only. Verified session context supplies organization, agent, call, session, generation and worker identity. Stored immutable tool versions supply executor configuration and credential references. The gateway owns invocation identity and idempotency. Tool results remain untrusted.

## Schema profile

Require an object root, explicit properties, and additionalProperties: false recursively. Require descriptions on model-facing properties.

Bound strings, arrays and numeric values; finite enums may supply equivalent bounds. Validate required names, supported formats and patterns. Root descriptions are optional; property descriptions are mandatory. Reject default in v1; omitted optional arguments may receive documented business defaults in the executor, not during schema validation.

The date-time format uses RFC 3339 with uppercase separators and seconds from 00 through 59. Mathematically integral JSON numbers (including 1.0 and 1e0) satisfy integer constraints. Reject unknown keywords, references, combinators and open objects in v1. Use Go RE2-compatible patterns with full-string matching (implicitly wrapped in absolute anchors); this intentionally differs from standard JSON Schema substring matching.

Property names must be 1–64 ASCII characters, begin with a letter or underscore, and contain only letters, digits, underscores or hyphens, with at least one letter or digit. Reserved names are compared case-insensitively after removing separators at every object depth. The deny list covers scope, invocation identity, credentials, Knowledge identifiers, destinations and network configuration; it is defense in depth, not an authorization boundary.

Reject duplicate JSON keys and enforce payload, depth and schema complexity limits. Empty closed objects are valid.

Proposed limits: 16 KiB schema and argument payload, depth 4, 64 total properties, 64 enum values, 64-character tool names. Confirm provider compatibility before freezing these limits. Require bounded output schemas for customer tools; output validation is not a trust guarantee.

Never accept trusted scope, credentials, executor URLs, methods or authentication headers from model arguments. Resource identifiers require independent authorization. Session-derived destinations cannot be overridden by model arguments. Finite routing aliases resolve through server-owned configuration.

Compile schemas at registration or immutable version loading and retain the compiled validator for concurrent invocation validation. The registry will own version-scoped retention; no global cache is introduced here. Registration diagnostics wrap tool_schema_invalid; invocation validation returns only tool_schema_invalid or tool_arguments_invalid, after authorization.

## Authorization and execution

1. Bound transport envelope and verify signed capability.
2. Resolve the authorized immutable binding and version; check live session and operation.
3. Verify argument digest and validate the stored schema; apply resource and business policy.
4. Atomically consume the grant with live-policy rechecks before dispatch.
5. Dispatch through a typed executor selected by stored configuration.
6. Persist outcome and return bounded, validated, sanitized output.

Unauthorized requests receive uniform denials before tool-specific validation. Preserve existing single-use grants, tenant isolation and revocation semantics. Grant expiry controls admission; execution has its own bounded deadline. External writes need persistent logical operation identity and downstream idempotency support; ambiguous outcomes must not be blindly retried.

## Implementation sequence

- [ ] Implement and test the restricted schema profile, including existing call_status and search_knowledge definitions.
- [ ] Introduce reusable versioned definitions, agent bindings and session snapshots; migrate existing built-ins without widening access.
- [ ] Generalize authorization and invocation consumption; preserve live session checks and bind tool version, operation and arguments.
- [ ] Introduce typed executor dispatch; migrate built-ins and verify Knowledge attachment isolation.
- [ ] Add customer HTTP tools only after outbound network policy, credential isolation, response bounds and write outcome handling are tested.
- [ ] Add integration tests for cross-tenant denial, revocation, replay, malformed unauthorized requests, provider compatibility and ambiguous writes.

No external actions are enabled by this specification. Existing Knowledge behavior remains unchanged.

## Versioned call status

The built-in catalogue seeds `call_status` version 1. The control plane compiles its stored input and output schemas at startup. An agent permission pins an immutable binding identity to that version.

The existing runtime session row snapshots the binding IDs. Authorization and consumption resolve those IDs against current bindings and require the pinned version. Platform-owned built-ins share the catalogue with organization-owned definitions.

Each grant refers to an invocation linked to that snapshot. Consumption still checks the live binding, session generation, argument digest, and expiry. Disabling a binding revokes it for active sessions. Enabling the permission again creates a new binding for future sessions.

Knowledge search uses the same grant and dispatch path. Admission snapshots its built-in binding for agents with Knowledge attached. The gateway verifies the live attachment at authorization and consumption.

The Knowledge executor resolves the current active revisions before searching and rechecks those revisions before returning excerpts. Search shares the invocation ledger and retains its existing billing behavior without a separate tool-token charge. Customer tool publishing and HTTP execution are later increments.
