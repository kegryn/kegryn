# Call transfer and human handoff

## Status

The database can store transfer attempts linked to a logical call. A signaling worker and the public transfer route still need implementation.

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

The proposed operation uses the existing call-write authorization and `Idempotency-Key` header. It returns `202 Accepted` with data containing `transfer_id` and `status: "pending"` after recording the attempt and handing it to a worker. One transfer can be pending per call. An accepted response means the attempt started. A later event reports whether the transfer completed, failed or was cancelled.

Cold and warm modes share the same transfer record. The record belongs to the call's organization and keeps the logical call ID stable. The worker must validate live call state, destination permissions, outbound routing and capacity before dialing. Cancellation and status retrieval remain open contract decisions.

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

## Current signaling

The OpenSIPS client exposes origination and hangup for individual SIP dialogs. Inbound signaling links the caller to one AI runtime session. Warm handoff needs a separate destination leg, a private media path for consultation and a confirmed bridge to the caller. Implement that lifecycle before exposing a route that accepts warm handoff requests.

## OpenSIPS dialog ownership

OpenSIPS `b2b_entities` owns the SIP dialogs. `b2b_logic` owns their relationship and coordinates signaling. Go owns authorization, durable state and timeouts. JetStream delivers workflow commands to the controller, which invokes OpenSIPS over private MI and reconciles signaling outcomes before retrying. RTPengine relays media, and the Python agent supplies consultation audio.

The isolated [ownership check](../containers/opensips/tests/b2b_ownership.py) sends a local caller INVITE through OpenSIPS to a simulated agent. It checks that the SIP Call-IDs differ and MI associates both dialogs with one B2B session key. Run it in an isolated environment with Python 3 and the pinned OpenSIPS modules installed.

```sh
python3 containers/opensips/tests/b2b_ownership.py
```

Production ingress currently authenticates and admits the call, negotiates RTPengine media, and tracks a proxy dialog before relaying to voice signaling. A B2BUA ingress must preserve those checks while correlating both SIP Call-IDs with the logical call and OpenSIPS node. The B2B session key identifies the live session on that node. In OpenSIPS 4.0.1, the basic MI bridge command replaces a peer. The warm flow needs explicit private consultation and acceptance before that replacement, plus confirmation and recovery if a destination declines or times out.
