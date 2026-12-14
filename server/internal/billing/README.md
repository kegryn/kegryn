# Paddle subscriptions and prepaid billing

Configure the API key, endpoint secret, environment and three product/price pairs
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
- `transaction.completed`, `transaction.canceled`, `transaction.payment_failed`,
  `transaction.past_due`
- `adjustment.created` and `adjustment.updated`

The SDK verifies the original request body. Subscription creation binds
the customer through the locally recorded Paddle transaction ID. A payment
that arrives before its subscription or matching period returns 503 so
Paddle can retry. Replay failed events from Paddle after fixing configuration
or delivery order. Event receipts and financial effects commit together.

## Subscription management

Configure USD monthly catalog prices and give the backend Paddle subscription
write and customer portal session permissions. Owners and admins can send
JSON to `POST /v1/organizations/{organization_id}/billing/subscription`.
HTTP 202 acknowledges the Paddle request. Signed webhooks control access.

| Request body | Effect |
| --- | --- |
| `{"action":"change_plan","plan":"growth"}` | Paddle charges the prorated difference immediately and prevents the change on payment failure. |
| `{"action":"change_plan","plan":"starter"}` | Starter limits apply when Paddle confirms the change. Existing credits remain until expiry. The lower price starts next renewal. |
| `{"action":"cancel"}` | Cancel at the next billing boundary. |
| `{"action":"pause"}` | Pause at the next billing boundary. |
| `{"action":"resume"}` | Resume a paused subscription immediately with a new paid period. |

A completed mid-period upgrade grants the remaining fraction of the $170
difference in monthly allowances. Kegryn uses Paddle's item proration rate,
rounded down to whole micros. A halfway upgrade adds $85. The original
expiry stays in place. Starter access continues while payment is pending.
A scheduled pause or cancellation takes precedence over renewal grace.
Paused and canceled organizations fall back to Developer with prepaid funds.

Failed renewals preserve paid capabilities for 72 hours from the funded
period end. Retries do not extend grace. No monthly credits are issued until
payment completes. Calls and token issuance still require spendable funds.
Enterprise contracts require separate handling.

Use `POST /v1/organizations/{organization_id}/billing/portal` to obtain a fresh
Paddle overview URL for the bound customer. Open it directly and never log
or cache the URL. Customers can update their payment method there.

## Refunds and disputes

Initiate refunds and handle disputes in Paddle. Approved adjustments reverse
the corresponding proportion of the original grant, capped at that grant.
Pending or rejected refunds do not debit funds. A full reversal removes the
affected paid access. A reversed upgrade leaves the base Starter allocation.
A chargeback warning suspends wallet spending pending reversal. Chargeback
reversals restore only the amount previously deducted.

If a refund exceeds free credit, the shortfall offsets future credits in
the same bucket, including returned reservations. Historical monthly
adjustments are recorded without changing a replacement grant. Reconcile
the ledger against free credit plus escrow less outstanding debt.
Adjustments require a matching local funding record. Before rollout,
reconcile any payments predating migration 034 and replay unmatched events.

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
metering. Runtime and authorization charges are enforced by default. Auto-recharge remains inactive.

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

## Prepaid checkout

Set `PADDLE_TOPUP_PRODUCT_ID` and `PADDLE_TOPUP_PRICE_ID` to a one-time
$1 USD catalog item. Enable quantities from 10 through the maximum purchase
you support. Use USD, no discounts or currency conversion, and tax-exclusive
pricing. Taxes do not increase the wallet balance.

An owner or admin can request a payment link with
`POST /v1/organizations/{organization_id}/billing/top-up` and a JSON body
such as `{"request_id":"1680520d-799b-4763-88d5-349ce2b92307","amount_usd":10}`.
Use a new UUID for each purchase and reuse it for retries. The amount is
an integer number of dollars. Open the returned URL. Only a signed
`transaction.completed` matching the stored transaction, customer binding,
price, product, quantity and totals credits the wallet. Investigate failed
deliveries in Paddle before retrying. Prepaid credits do not expire.

## Runtime charging

Each admission reserves 30 seconds ($0.015) before contacting the worker.
Balances exclude reserved funds. The ledger records consumption and funding.
To reconcile a wallet, include its outstanding reservations. Eligible monthly
credits are spent first. A replacement grant cannot inherit an old hold.

The worker renews every second. PostgreSQL measures elapsed time from activation.
Each renewal charges newly completed seconds at 500 micros each and replenishes
the hold. Failure to fund a full lease fences the session and returns unused
credit. The last partial second rounds up once. Rejected starts cost nothing.
The session recovery job settles abandoned holds with the session transition.
For a stale worker it uses the last confirmed update and excludes downtime.
Settlement is capped by call end and the funded deadline.

A live, funded tool authorization costs 1,000 micros. The task binding, debit
and ledger entry commit together after successful signing. Retries of the same
task cannot mint or charge twice. Paddle is outside both runtime paths.

## Testing

Set `BILLING_TEST_DATABASE_URL` to a disposable PostgreSQL database with
extension privileges and run `go test -count=1 ./internal/billing/...` from
the server directory. The integration test creates a private schema and
runs the Paddle Go SDK against a local HTTP test server. No Paddle credentials are needed.
