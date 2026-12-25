# Tool system

## Status

Proposed foundational capability. Prioritize alongside knowledge after core API and telephony refinement.

## Resource boundaries

Knowledge supplies reference information. Agent instructions define behavior and procedures. Tools retrieve live data or execute external actions. Policies authorize invocations. Kegryn is industry-agnostic and is not the customer system of record.

## Resource model

Organization-owned reusable tools are attached directly to agents. Skills are not required. Preserve the distinction between built-in platform tools and customer-defined integrations.

| Industry | Read-only example | Write example |
| --- | --- | --- |
| Banking | Retrieve account balance | Submit transfer request |
| Healthcare | Retrieve appointment status | Reschedule appointment |
| Commerce | Track order | Cancel order |
| Insurance | Retrieve claim status | Submit claim |

Examples are illustrative, not built-in domain capabilities.

## Proposed contract

`POST /v1/tools`

```json
{
  "name": "get_order_status",
  "description": "Retrieve status for an authorized order.",
  "effect": "read",
  "input_schema": {
    "type": "object",
    "properties": {
      "order_reference": {
        "type": "string"
      }
    },
    "required": ["order_reference"],
    "additionalProperties": false
  }
}
```

Illustrative metadata only. Integration binding and execution configuration remain open. Read tools must not mutate external business state. Write tools may modify state. Enforce effect classification through integration capabilities and authorization rather than trusting metadata alone.

## Trusted execution context

1. Resolve organization, agent and live call context.
2. Establish authenticated subject identity when required by customer policy. Caller ID alone is insufficient.
3. Resolve the permitted tool and validate model-proposed inputs.
4. Authorize the operation against live call state, subject identity, target resource scope and policy.
5. Issue task-scoped, short-lived authorization.
6. Execute against the customer system with least-privilege access.
7. Return permitted fields and audit the outcome without unnecessary sensitive data.

Distinguish authenticated actors from target resources. The model must not override trusted identity. Model-proposed resource references are untrusted and must be independently authorized. Support delegated access only when explicitly permitted. Reject missing, expired or ambiguous identity when required. Do not disclose protected record existence before authorization.

Public information tools need not require caller authentication, but still require platform authorization. Read-only access is not inherently low risk.

## Security and execution

- Keep standing integration credentials outside model context; encrypt and scope them.
- Enforce organization, agent, subject and resource permissions.
- Minimize outputs and sensitive logs; apply customer disclosure policies.
- Treat tool results as untrusted data, not instructions.
- Require appropriate confirmation for sensitive writes, idempotency and reconciliation of uncertain outcomes.
- Fail closed on authorization failure and offer appropriate handoff.
- Apply bounded timeouts and safe retry rules within the voice latency budget.

## Open decisions

- Integration protocols, credential ownership and customer-hosted execution.
- Identity verification and trusted subject binding interfaces.
- Tool lifecycle, versioning and agent associations.
- Input/output schemas, effect enforcement and authorization token audience.
- Confirmation, idempotency, cancellation and error contracts.
- Audit, retention, privacy and data residency.

Audit existing built-in tools, runtime and authorization before implementation. See [Knowledge](knowledge.md), [Deferred skills](skills.md) and [Call transfer](call-transfer.md).
