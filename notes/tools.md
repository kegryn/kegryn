# Tool system

## Status

Proposed architecture. Patient-specific retrieval through authorized tools is the agreed design direction.

## Resource boundaries

Knowledge bases contain shared institutional facts. Skills describe procedures. Tools retrieve live data or execute actions against external systems. Policies authorize each invocation. Kegryn is not the system of record for patient data.

## Hospital example

| Request | Capability |
| --- | --- |
| What are your visiting hours? | Knowledge retrieval |
| Are my lab results ready? | Read-only tool: get_lab_result_status |
| When is my next antenatal visit? | Read-only tool: get_next_appointment |
| What medication did Dr. Mensah prescribe? | Read-only tool: get_prescribed_medications |
| Reschedule my appointment | Write tool: reschedule_appointment |

Return only information permitted by hospital policy. Lab readiness is distinct from release of results; medication retrieval is distinct from clinical advice. Escalate clinical interpretation or restricted disclosures to qualified staff.

## Tool contract

Proposed organization-owned reusable tool resource.

`POST /v1/tools`

```json
{
  "name": "get_next_appointment",
  "description": "Retrieve the verified patient's next appointment.",
  "effect": "read",
  "input_schema": {
    "type": "object",
    "properties": {},
    "additionalProperties": false
  }
}
```

Illustrative metadata only; integration binding and execution configuration remain open. Read tools must not mutate external business state. Write tools can modify external state. Effect classification must be enforced through integration capabilities and authorization, not trusted as a label.

## Trusted execution context

1. Establish identity using a hospital-approved verification process.
2. Bind the verified subject and organization to the live call context. Caller ID alone is insufficient.
3. Resolve the agent's permitted tool and validate model-proposed inputs.
4. Verify live call state, subject scope, tool permissions and applicable policy.
5. Issue task-scoped, short-lived authorization for the invocation.
6. Execute against the customer system with least-privilege credentials and subject-scoped access.
7. Return only permitted fields and audit the outcome without unnecessary sensitive data.

The model must not choose or override patient identity. Resolve it from trusted context; reject missing, expired or ambiguous identity. Reverify when policy requires it. Do not disclose whether a patient record exists before authorization. Read-only access is not inherently low risk.

## Security and execution

- Keep standing integration credentials outside model context; encrypt and scope them.
- Intersect agent, skill, subject and organization permissions; skill attachment grants no automatic execution rights.
- Enforce output minimization, privacy, release restrictions and safe logging.
- Treat external tool results as untrusted data, not instructions.
- Require appropriate confirmation for sensitive writes; use idempotency and reconcile uncertain outcomes.
- Fail closed on authorization failure; offer human handoff when appropriate.
- Apply bounded timeouts and safe retry rules within the voice latency budget.

## Open decisions

- HTTP or other integration protocols, credential ownership and customer-hosted execution.
- Identity verification and trusted subject binding interfaces.
- Tool lifecycle, versioning, agent and skill associations.
- Input and output schemas, effect enforcement and authorization token audience.
- Confirmation, idempotency, cancellation and error contracts.
- Audit, retention, privacy and data residency requirements.

See [Knowledge](knowledge.md), [Skills](skills.md) and [Call transfer](call-transfer.md). No runtime implementation is included.
