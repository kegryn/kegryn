# Paddle subscriptions

Configure the API key, endpoint secret, environment and two product/price pairs
from the same Paddle account. Use monthly Starter and Growth prices, one unit
each, with an approved default payment link that loads Paddle.js. Sandbox
and production require separate databases and credentials.

An organization owner or admin can send an authenticated request to
`POST /v1/organizations/{organization_id}/billing/checkout` with
`{"plan":"starter"}` or `{"plan":"growth"}`. Open the returned `url`.
An existing pending checkout for that plan is reused. Cancel an abandoned
transaction in Paddle before changing plans. A redirect grants no credits.

Register `POST /v1/webhooks/paddle` in Paddle for these events.

- `subscription.created`, `subscription.activated`, `subscription.updated`,
  `subscription.paused`, `subscription.resumed`, `subscription.canceled`,
  `subscription.past_due`, `subscription.trialing`
- `transaction.completed` and `transaction.canceled`

The SDK verifies the original request body. Subscription creation binds
the customer through the locally recorded Paddle transaction ID. A payment
that arrives before its subscription or matching period returns 503 so
Paddle can retry. Replay failed events from Paddle after fixing configuration
or delivery order. Event receipts and financial effects commit together.

Only an active subscription with a matching funded period and price enables
paid features. Other self-service states fall back to Developer and preserve
prepaid funds. Enterprise requires separate contract handling. Upgrades,
proration, refunds and prepaid purchases require additional reconciliation.

## Plan comparison

All plans include BYOC SIP, KYOK, call-bound identity and PII redaction.
Developer, Starter and Growth share a $10 minimum top-up, $0.03 per runtime
minute and $0.001 per authorization token. Enterprise contracts specify
the minimum top-up, volume rates and auto-recharge terms.

| Commercial terms | Developer | Starter | Growth | Enterprise |
| --- | ---: | ---: | ---: | ---: |
| Monthly price | $0 | $49 | $199 | Custom |
| Monthly usage credits | $0 | $50 | $220 | Contract |
| Concurrent calls | 2 | 10 | 50 | 250+ |
| Seats including the owner | 1 | 3 | 10 | Custom |
| Log retention | 24 hours | 7 days | 30 days | Custom |
| Support | Community | Email | Priority email | Dedicated |

Each higher tier includes the capabilities of the previous tier.

| Available from | Additional capabilities |
| --- | --- |
| Developer | Auto-recharge for self-service plans |
| Starter | Multi-trunk failover and BYOS audio storage |
| Growth | Customer-managed KMS, custom token policies, advanced audit exports and OpenTelemetry export |
| Enterprise | Dedicated infrastructure, private networking and SAML/OIDC SSO |

## Current enforcement

The tables describe commercial terms. The server currently enforces session
and seat limits, call history visibility, BYOS integration creation and
custom token policy eligibility. Enterprise requires a contract resolver.
Organizations without an eligible self-service subscription fall back to
Developer limits. Checkout and payment processing are independent of runtime
metering. Live deductions and auto-recharge remain inactive.

Admission counts distinct calls with starting, active or stopping sessions.
Capacity checks serialize on the organization row using READ COMMITTED.
Invitations check availability at creation and acceptance. Only active members
consume seats. Existing sessions and members survive downgrades.

Conversation policies may shorten the history window. Expired terminal calls
are excluded from call detail and list responses. This is a visibility limit.
Call data remains stored. Recording deletion and audit retention are independent.
Hangup, session stop and credential revocation remain available.

The standard `call_status.read` permission remains available to every eligible
organization. A tool binding with a `token_policy` configuration key requires
custom authorization eligibility. This check grants no new operations or
claims. Live assignment, generation, task and signature checks still apply.

## Future metering integration

`billing.New` builds the local entitlement, wallet, admission and usage services.
Only the checkout and webhook handlers depend on the Paddle integration.
Inject the relevant service from the module into each consuming component.
Use `module.Entitlements.WithTx(tx).Resolve` for checks inside a transaction.

Use `module.Admission.Reserve` in a READ COMMITTED transaction for an existing call.
Commit before starting work. Each reservation covers one interval, capped
at one hour and the monthly credit deadline when applicable. Settle before
expiry using `module.Usage.Consume` with a stable interval source key. Settlement
releases the slot. Reserve again before continuing. Expired rows are ignored
and can be removed by `admission.ReleaseExpired`. Use a unique invocation ID
as the source for each authorization token.

Use `module.Usage.Settle` when a caller owns the transaction. Roll back the
whole transaction on any error. Return a token only after commit.

Runtime and token issuance currently use local policy checks only.

## Testing

Set `BILLING_TEST_DATABASE_URL` to a disposable PostgreSQL database with
extension privileges and run `go test -count=1 ./internal/billing/...` from
the server directory. The integration test creates a private schema and
runs the Paddle Go SDK against a local HTTP test server. No Paddle credentials are needed.
