# Call transfer and human handoff

## Status

Proposed architecture. Existing SIP transfer, bridging and multi-leg capabilities require an implementation audit.

## Objective

Allow callers to reach a human when automation cannot resolve a request or the caller explicitly requests human assistance. Provide telephony primitives rather than a complete contact center.

## Handoff modes

| Mode | Behavior |
| --- | --- |
| Cold transfer | Transfer the caller directly to a destination. |
| Warm transfer | Contact a human, provide authorized context and connect the caller after acceptance. |
| Human takeover | A human joins the existing call and replaces the AI agent. |
| Callback | Arrange follow-up through an authorized external workflow when no human is available. |

## Call model

Distinguish a logical call from SIP dialogs, call legs and AI runtime sessions. A logical call can have multiple legs and runtime sessions over its lifetime. Preserve call identity, organization ownership, event correlation and recording policy across handoffs.

```text
Logical call
├── Caller leg
├── AI runtime session
└── Human destination leg
```

A runtime session is not itself a SIP leg. A cold transfer may relinquish media control; continued visibility depends on the transfer mechanism and carrier support.

## Proposed API

`POST /v1/calls/{call_id}/transfer`

```json
{
  "destination": "sip:support@example.com",
  "mode": "warm"
}
```

Proposed modes: cold and warm. Destination format, transfer identity, asynchronous response, cancellation and status retrieval remain open contract decisions.

## Agent authorization

Introduce a proposed built-in transfer_call tool. The model proposes a transfer; the platform verifies organization ownership, live call state, destination permissions, policy and capacity before execution. Use call-bound authorization and prevent unauthorized destinations, duplicate transfers and uncontrolled loops. Share only authorized context with the receiving human.

## Transfer lifecycle

For warm transfer, preserve the caller connection while contacting the destination. Connect the parties only after acceptance. Release the AI session after successful handoff. On rejection, timeout or failure, recover the caller to the original session where possible or use an explicitly configured fallback. Do not claim a transfer succeeded before confirmation.

## Open architectural decisions

- SIP REFER versus platform-controlled bridging, including carrier compatibility.
- Logical call and leg persistence, state transitions and event contracts.
- Destination configuration, trunk selection and routing permissions.
- Hold behavior, context delivery, cancellation and failure recovery.
- Admission, concurrency, billing and recording across overlapping legs.
- Privacy, consent and retention during human handoff.
- Human takeover interface and external callback integration.

## Implementation order

1. Audit existing call, SIP dialog, media and runtime session architecture.
2. Define logical calls and call legs.
3. Implement cold transfer.
4. Implement warm transfer with failure recovery.
5. Implement human takeover.
6. Consider conferencing if required.

No runtime implementation is included in this note.
