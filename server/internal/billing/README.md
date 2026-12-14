# Paddle subscriptions and prepaid billing

## Billing API

All routes below use a signed user assertion and the active organization's
`X-Organization-ID` header. The server checks membership before serving reads.
Owners and admins can submit changes. Responses use `Cache-Control: no-store`.
Amounts ending in `_micros` represent millionths of a US dollar.

| Method and path | Result or request |
| --- | --- |
| `GET /v1/billing` | Organization ID, currency, effective entitlements, wallet and current subscription |
| `GET /v1/billing/plans` | Public prices, monthly grants, minimum top-ups, limits and Enterprise custom terms |
| `GET /v1/billing/entitlements` | Effective local rates, capacity and feature eligibility |
| `GET /v1/billing/wallet` | Available funds, reservations, debt, monthly spending and recharge settings |
| `GET /v1/billing/usage` | Meter, quantity, unit price, charge and occurrence time |
| `GET /v1/billing/ledger` | Signed amounts by bucket, entry kind and creation time |
| `GET /v1/billing/subscription` | Current Paddle plan, status, period and scheduled changes. `subscription` is null without a current subscription |
| `POST /v1/billing/checkout` | Send `{"plan":"starter"}` or `{"plan":"growth"}` for a checkout URL |
| `POST /v1/billing/top-up` | Send an integer `amount_usd` and UUID `request_id` for a one-time checkout URL |
| `POST /v1/billing/portal` | Get a new Paddle portal URL |
| `POST /v1/billing/subscription/change` | Send the target `plan` for a prorated upgrade or downgrade |
| `POST /v1/billing/subscription/cancel` | No body required. Schedule cancellation at the next billing boundary |
| `PUT /v1/billing/auto-recharge` | Replace recharge settings using the wallet example below |

Usage and ledger accept `limit` (1–100, default 50), `offset` (default 0),
and optional RFC3339 `from` (inclusive) and `to` (exclusive). Each page is
ordered newest first with an ID tie-breaker. The response data contains
`usage` or `ledger`, plus `limit`, `offset` and `has_more`. New records can
shift offsets between requests. Use a fixed upper time bound for exports.

The existing organization-scoped routes remain available, including the
subscription actions for pause and resume. The subscription view reports
provider state. Use entitlements to determine current access during a
payment failure, grace period or pending plan change.

## Paddle setup

Configure the API key, endpoint secret, environment and three product/price pairs
from the same Paddle account. Use monthly Starter and Growth prices, one unit
each, with an approved default payment link that loads Paddle.js. Sandbox
and production require separate databases and credentials.

An organization owner or admin can send an authenticated request to
`POST /v1/billing/checkout` with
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

Failed renewals preserve paid capabilities for 24 hours from the funded
period end. Retries do not extend grace. No monthly credits are issued until
payment completes. Calls and token issuance still require spendable funds.
Enterprise contracts require separate handling.

Use `POST /v1/billing/portal` to obtain a fresh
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
Adjustments require a matching local funding record. Replay
unmatched events after the original payment has been processed.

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
| Developer | Low-balance alerts and spending limits |
| Starter | Optional automatic recharge, multi-trunk failover and BYOS audio storage |
| Growth | Customer-managed KMS, custom token policies, advanced audit exports and OpenTelemetry export |
| Enterprise | Dedicated infrastructure, private networking and SAML/OIDC SSO |

## Current enforcement

`GET /v1/billing/entitlements` returns the
effective plan, limits, usage prices and feature eligibility. Kegryn resolves
the organization locally on each protected operation. Standard authorization
and tenant isolation still apply. Active organizations without a paid plan
or current contract receive Developer limits. Runtime and authorization
charges are enforced by default. Automatic recharge requires enrollment.

- Starter and above may supply up to eight distinct `fallback_trunk_ids`
  with an outbound `trunk_id`. Kegryn picks the first eligible trunk in order
  before dialing. Database failures and ambiguous SIP outcomes stop selection.
  Multiple endpoints on a single trunk remain available to every plan.
- Starter and above can configure and use BYOS. A Growth or Enterprise
  integration can include `kms_key_id`, an AWS KMS key ARN in the bucket
  region. Verification and audio uploads request SSE-KMS. Testing, rotation,
  upload and playback recheck eligibility. Deletion remains available.
- Growth and Enterprise may set `token_ttl_seconds` from 1 through 9 on an
  enabled tool. Omitting it on replacement restores the ten-second default.
  Issuance and redemption check the binding and the effective plan.
- Growth and Enterprise can download `GET /audit-events/export` as NDJSON
  with the list filters and pagination. `GET /calls/{id}/trace` returns an
  OTLP protobuf lifecycle span from completed call timestamps within the
  history window. It excludes SIP addresses and private platform traces.

### Enterprise contracts

An operator can provision a term in `billing_contracts` for an existing
billing account without an open checkout or current subscription. Use
`CreateBillingContract` under the same account lock as checkout. The term
includes its start and excludes its end. A contract supplies call capacity,
seat count, history days and discounted positive integer micro-dollar rates.
A reservation keeps its quoted rate through settlement. New reservations
and tool authorizations resolve current prices. Contract provisioning is
outside the customer API. Dedicated infrastructure, private connectivity
and SSO require separate provisioning. Billing reports their eligibility.
Custom grants, invoicing and contract-specific recharge remain operational
responsibilities.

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
`POST /v1/billing/top-up` and a JSON body
such as `{"request_id":"1680520d-799b-4763-88d5-349ce2b92307","amount_usd":10}`.
Use a new UUID for each purchase and reuse it for retries. The amount is
an integer number of dollars. Open the returned URL. Only a signed
`transaction.completed` matching the stored transaction, customer binding,
price, product, quantity and totals credits the wallet. Investigate failed
deliveries in Paddle before retrying. Prepaid credits do not expire.

## Wallet settings and notifications

Owners and admins can inspect `GET /v1/billing/wallet`.
Replace recharge settings with `PUT /v1/billing/auto-recharge`.
Omit `usage_limit_micros` to preserve the current spending cap. All amounts are integer USD
micros. This example asks Paddle for a $20 recharge when free credit falls
to $5, limits automatic purchases to $60, and caps metered use at $100.

```json
{
  "auto_recharge": true,
  "threshold_micros": 5000000,
  "recharge_micros": 20000000,
  "recharge_limit_micros": 60000000,
  "usage_limit_micros": 100000000
}
```

Both budgets reset at the UTC calendar month boundary. Usage includes
monthly grants and prepaid funds consumed by runtime and tokens. Active
reservations also count against available budget. Zero disables the usage
cap. Lowering it preserves already reserved work and blocks new commitments
that exceed the cap. The purchase budget covers the face value of automatic
recharges initiated that month, excluding taxes, subscriptions and manual
checkouts. Refunds do not reopen the purchase budget.

Automatic recharge defaults off. It requires an active, funded Starter or
Growth subscription with no scheduled change. Developer accounts can use
manual checkout, alerts and the usage cap. Set a positive purchase budget
and a recharge of at least $10 in whole cents, larger than the threshold.
Choose a threshold that covers the scan interval, provider processing and
expected concurrent calls. A recharge cannot guarantee uninterrupted service.

The server checks batches of wallets every five seconds. Each wallet becomes
eligible for another scan after 30 seconds. It counts available prepaid and
eligible monthly credits after escrow. The default notification threshold
is $5. Subscribe organization webhooks to these transactional outbox events.

- `billing.wallet.low_balance` fires once per low-balance episode.
- `billing.wallet.recharge_failed` disables automatic charges. Update the
  payment method in Paddle before opting in again.
- `billing.wallet.recharge_uncertain` flags an ambiguous request or a missing
  result after ten minutes. The outstanding attempt blocks further charges.
  Confirm the transaction in Paddle and replay the terminal event. If Paddle
  never created a transaction, operator investigation is required.
- `billing.wallet.ledger_mismatch` suspends automatic recharge for review.
- `billing.wallet.payment_mismatch` suspends spending until verification succeeds.

## Reconciliation

Give the Paddle key event and transaction read permissions and permission
to create one-time subscription charges. Kegryn creates a non-catalog price
against the top-up product. The server-generated attempt ID travels in price
custom data. A completed transaction must match the recorded subscription,
customer, product and USD amount. Keep the charge tax-exclusive.

A server loop polls Paddle events every minute with a persisted cursor.
It reuses the webhook processor and event receipts. Out-of-order events
are retained for retry before the cursor advances. A separate transaction
lookup recovers pending checkouts and checks recorded funding at least once
per scan cycle, with a seven-day recheck interval after a match. Batches
are bounded, so large backlogs take multiple cycles.

An hourly wallet audit compares each ledger bucket with free balance plus
outstanding reservations minus debt under the wallet lock. Investigate
discrepancies using the ledger, reservations and Paddle receipts. The job
preserves financial records and never silently overwrites balances.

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

A self-service tool authorization costs 1,000 micros. The task binding, debit
and ledger entry commit together after successful signing. Retries of the same
task cannot mint or charge twice. Paddle is outside both runtime paths.

## Testing

Set `BILLING_TEST_DATABASE_URL` to a disposable PostgreSQL database with
extension privileges and run `go test -count=1 ./internal/billing/...` from
the server directory. The integration test creates a private schema and
runs the Paddle Go SDK against a local HTTP test server. No Paddle credentials are needed.
