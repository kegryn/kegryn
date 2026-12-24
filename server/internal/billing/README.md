# Paddle subscriptions and prepaid billing

## Billing API

All routes below use a native user session and the active organization's
`X-Organization-ID` header. The server checks membership before serving reads.
Owners and admins can submit changes. Responses use `Cache-Control: no-store`.
Amounts ending in `_micros` represent millionths of a US dollar.

| Method and path | Result or request |
| --- | --- |
| `GET /v1/billing` | Organization ID, currency, effective entitlements, wallet and current subscription |
| `GET /v1/billing/plans` | Public prices, monthly grants, minimum top-ups, limits and Sovereign custom terms |
| `GET /v1/billing/entitlements` | Effective local rates, capacity and feature eligibility |
| `GET /v1/billing/wallet` | Available funds, reservations, debt, monthly spending and recharge settings |
| `GET /v1/billing/usage` | Meter, quantity, unit price, charge and occurrence time |
| `GET /v1/billing/ledger` | Signed amounts by bucket, entry kind and creation time |
| `GET /v1/billing/subscription` | Current Paddle plan, status, period and scheduled changes. `subscription` is null without a current subscription |
| `POST /v1/billing/checkout` | Send `{"plan":"core"}` or `{"plan":"shield"}` for a checkout URL |
| `POST /v1/billing/top-up` | Send an integer `amount_usd` and UUID `request_id` for a one-time checkout URL |
| `POST /v1/billing/portal` | Get a new Paddle portal URL |
| `POST /v1/billing/subscription/change` | Send the target `plan` for a prorated upgrade or downgrade |
| `PUT /v1/billing/subscription/concurrency` | Set the total number of extra concurrency lines (0–250; Core is capped at 10) |
| `POST /v1/billing/subscription/cancel` | No body required. Schedule cancellation at the next billing boundary |
| `POST /v1/billing/subscription/pause` | Schedule a pause at the next billing boundary |
| `POST /v1/billing/subscription/resume` | Resume immediately with a new paid period |
| `GET /v1/billing/limits` | Read spending and call duration limits |
| `PATCH /v1/billing/limits` | Change individual limits |
| `GET /v1/billing/auto-recharge` | Read automatic recharge settings |
| `PUT /v1/billing/auto-recharge` | Replace automatic recharge settings |

Usage and ledger accept `limit` (1–100, default 50), `offset` (default 0),
and optional RFC3339 `from` (inclusive) and `to` (exclusive). Each page is
ordered newest first with an ID tie-breaker. The response data contains
`usage` or `ledger`, plus `limit`, `offset` and `has_more`. New records can
shift offsets between requests. Use a fixed upper time bound for exports.

The subscription view reports provider state. Use entitlements to determine
current access during a payment failure, grace period or pending plan change.

### Route ownership

Each capability registers its endpoints in its own `routes.go`. The billing
module wires dependencies in `module.go` and applies access checks in
`routes.go`. The `webhooks` module registers the signed Paddle endpoint
outside the authenticated billing group.

The `overview` handler combines entitlements, subscription and wallet data.
The `wallet` module serves balances and ledger history. The `automation`
module handles limits and recharge settings. Usage and ledger share
pagination through `pkg/listquery`.

## Paddle setup

Configure the API key, endpoint secret, environment and four product/price pairs
from the same Paddle account. Use monthly Core ($99) and Shield ($499) prices,
one unit each, with an approved default payment link that loads Paddle.js.
Sandbox and production require separate databases and credentials.

Startup verifies the four active products and prices through Paddle. Grant
price and product read access. Use standard tax-exclusive USD prices without
trials or overrides. Core and Shield require quantity 1. The one-time $1
top-up price accepts quantities 10 to 999999. A catalog mismatch or unavailable
Paddle API prevents startup.

Build the console with the public client-side token in
`NEXT_PUBLIC_PADDLE_CLIENT_TOKEN`. Approve `console.kegryn.com` in Paddle and
set the production default payment link to `https://console.kegryn.com/checkout`.
Use a separate sandbox build with a test token. Configure the production
notification destination at `https://api.kegryn.com/v1/webhooks/paddle` and
store its endpoint secret in `PADDLE_WEBHOOK_SECRET`. Use platform events
only in production. Send simulations only to an isolated sandbox database.

Open the checkout URL returned by the API. Kegryn reuses a pending checkout
for the same plan. Cancel an abandoned transaction in Paddle before switching
plans. A redirect grants no credits.

Register `POST /v1/webhooks/paddle` in Paddle for these events.

- `subscription.created`, `subscription.activated`, `subscription.updated`,
  `subscription.paused`, `subscription.resumed`, `subscription.canceled`,
  `subscription.past_due`
- `transaction.completed`, `transaction.canceled`, `transaction.payment_failed`,
  `transaction.past_due`
- `adjustment.created` and `adjustment.updated`

The SDK verifies the original request body. Subscription creation binds
the customer through the locally recorded Paddle transaction ID. A payment
that arrives before its subscription or matching period returns 503 so
Paddle can retry. Replay failed events from Paddle after fixing configuration
or delivery order. Event receipts and financial effects commit together.

## Concurrency add-ons

Set `PADDLE_LINE_PRODUCT_ID` and `PADDLE_LINE_PRICE_ID` to a recurring
$12 USD monthly catalog price. Configure quantities 1–250, tax exclusive,
with no trial or regional overrides. The Core and Shield base items stay at
quantity one. Core includes 15 concurrent calls and may add up to 10 sessions
for a cap of 25. Shield includes 50 concurrent calls. Sandbox and Sovereign
do not buy self-service add-ons.

Send `PUT /v1/billing/subscription/concurrency` with `{"extra_lines":5}`
for 20 concurrent calls on Core and a $159 monthly subscription before tax.
The quantity replaces the previous selection. Zero removes the add-on.
Increases use immediate Paddle proration with `prevent_change` on failure.
Decreases reduce new admission capacity when the subscription update arrives.
There is no refund or wallet credit. Existing calls continue, and the lower
quantity is billed on renewal. Switching plans removes all extra lines.

HTTP 202 acknowledges the command. Read `extra_lines` and `funded_extra_lines`
on the subscription for the provider quantity and payment progress. Use
`GET /v1/billing/entitlements` for the effective concurrent call limit.
An increase needs both the subscription update and a completed payment.
The server retries out-of-order events. Extra lines expire at the funded
period boundary even when base benefits enter renewal grace. Standalone
line payments do not issue wallet credits. A dispute, reversal or payment
mismatch on a line payment suspends all added capacity for that period
until resolved. Worker and infrastructure limits remain independent.

## Subscription management

Grant the backend Paddle subscription write and customer portal session
permissions. HTTP 202 acknowledges a request. Signed webhooks control access.

Use `POST /v1/billing/subscription/change` with `{"plan":"shield"}` for an
upgrade or `{"plan":"core"}` for a downgrade. Paddle charges the prorated
upgrade immediately. The lower price starts at renewal for a downgrade.
Cancellation, pause and resume each use a separate POST without a body.

A completed mid-period upgrade grants the remaining fraction of the $305
difference in monthly allowances. Kegryn uses Paddle's item proration rate,
rounded down to whole micros. A halfway upgrade adds $152.50. The original
expiry stays in place. Core access continues while payment is pending.
A scheduled pause or cancellation takes precedence over renewal grace.
Paused and canceled organizations fall back to Sandbox with prepaid funds.

Failed renewals preserve paid capabilities for 24 hours from the funded
period end. Retries do not extend grace. No monthly credits are issued until
payment completes. Calls and token issuance still require spendable funds.
Sovereign contracts require separate handling.

Use `POST /v1/billing/portal` to obtain a fresh
Paddle overview URL for the bound customer. Open it directly and never log
or cache the URL. Customers can update their payment method there.

## Refunds and disputes

Kegryn purchases are non-refundable. Reconcile mandatory provider reversals
and disputes reported by Paddle. Approved adjustments reverse
the corresponding proportion of the original grant, capped at that grant.
Pending or rejected refunds do not debit funds. A full reversal removes the
affected paid access. A reversed upgrade leaves the base Core allocation.
A chargeback warning suspends wallet spending pending reversal. Chargeback
reversals restore only the amount previously deducted.

If a refund exceeds free credit, the shortfall offsets future credits in
the same bucket, including returned reservations. Historical monthly
adjustments are recorded without changing a replacement grant. Reconcile
the ledger against free credit plus escrow less outstanding debt.
Adjustments require a matching local funding record. Replay
unmatched events after the original payment has been processed.

## Plan comparison

All plans include BYOC SIP, KYOK, call-bound identity and 8 kHz VAD. Sandbox
uses prepaid funds. Add a $10 minimum prepaid top-up or upgrade to Core.
Sandbox, Core and Shield share a $10 minimum top-up, $0.03 per runtime
minute, $0.001 per authorization token and $12 per extra concurrent session
each month. Sovereign contracts specify the minimum top-up, volume rates and
auto-recharge terms.

| Commercial terms | Sandbox | Core | Shield | Sovereign |
| --- | ---: | ---: | ---: | ---: |
| Monthly price | $0 | $99 | $499 | Custom ($2,500+/mo commit) |
| Included usage credit | None | $70/mo (no rollover) | $375/mo (no rollover) | Contract |
| Concurrent calls | 5 (test) | 15 (+$12/session/mo, cap 25) | 50 (+$12/session/mo) | 250+ dedicated |
| Seats including the owner | 1 | 3 | 10 | Custom |
| Log retention | 24 hours | 7 days | 30 days | Custom |
| Support | Community | Email | Priority email | Dedicated |

Unused included credits stop being spendable at the end of the funded period,
even during renewal grace. A new grant replaces the previous monthly balance.
Purchased prepaid credits remain separate.

Each higher tier includes the capabilities of the previous tier.

| Available from | Additional capabilities |
| --- | --- |
| Sandbox | Low-balance alerts and spending limits |
| Core | BYOS audio storage, multi-trunk failover and subscription-based auto-recharge |
| Shield | Custom token policies and SIEM / OTel streaming |
| Sovereign | Dedicated infrastructure, private networking, hardware-backed token policies, custom retention and SAML/OIDC SSO |

## Current enforcement

Kegryn resolves entitlements locally for each protected operation.
Standard authorization and tenant isolation still apply. Active organizations without a paid plan
or current contract receive Sandbox limits. Runtime and authorization
charges are enforced by default. Automatic recharge requires enrollment.

- Core and above may supply up to eight distinct `fallback_trunk_ids`
  with an outbound `trunk_id`. Kegryn picks the first eligible trunk in order
  before dialing. Database failures and ambiguous SIP outcomes stop selection.
  Multiple endpoints on a single trunk remain available to every plan.
- Core and above can record to customer-owned S3-compatible storage. Configure
  encryption on the destination bucket. Recordings contain original audio.
- All plans mask credentials and redact personal information from
  transcripts, responses and tool data.
- Shield and Sovereign may set `token_ttl_seconds` from 1 through 9 on an
  enabled tool. Omitting it on replacement restores the ten-second default.
  Issuance and redemption check the binding and the effective plan.

Admission counts distinct calls with starting, active or stopping sessions.
New calls and subscription updates serialize on the organization row.
Admission uses READ COMMITTED and checks database time after taking the lock.
New calls are denied while usage meets or exceeds the current limit.
Active calls can renew while funds, duration and traffic policies permit.
Invitations check availability at creation and acceptance. Only active members
consume seats. Existing sessions and members survive downgrades.

Conversation policies may shorten the history window. Expired terminal calls
are excluded from call detail and list responses. This is a visibility limit.
Call data remains stored. Recording deletion and audit retention are independent.
Hangup, session stop and credential revocation remain available.

Every eligible organization can use `call_status.read`. Custom token lifetimes
preserve live assignment, generation, task and signature checks.

### Sovereign contracts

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

Use `PATCH /v1/billing/limits` to change at least one limit. Omitted limits
remain unchanged. Each defaults to zero, which clears the limit. Explicit
call durations range from 1 to 86,400 seconds. This example caps metered use
at $15 per day and $100 per month and limits each call to 30 minutes.

```json
{
  "daily_limit_micros": 15000000,
  "monthly_limit_micros": 100000000,
  "max_call_seconds": 1800
}
```

Use `PUT /v1/billing/auto-recharge` to replace the recharge settings.
This example requests a $20 recharge when free credit falls to $5 and
limits automatic purchases to $60 per month. Spending and duration limits
remain unchanged.

```json
{
  "auto_recharge": true,
  "threshold_micros": 5000000,
  "recharge_micros": 20000000,
  "recharge_limit_micros": 60000000
}
```

Each GET returns its corresponding fields under `data`. Successful writes
return 204.

The daily limit resets at midnight UTC. Monthly usage and recharge budgets
reset at the UTC calendar month boundary. Usage includes
monthly grants and prepaid funds consumed by runtime and tokens. Active
reservations also count against available budget. Zero disables the usage
cap. Lowering it preserves already reserved work and blocks new commitments
that exceed the cap. The purchase budget covers the face value of automatic
recharges initiated that month, excluding taxes, subscriptions and manual
checkouts. Refunds do not reopen the purchase budget.

Automatic recharge defaults off. It requires an active, funded Core or
Shield subscription with no scheduled change. Sandbox accounts can use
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

Admission reserves 30 seconds before contacting the worker ($0.015 at
self-service rates).
Balances exclude reserved funds. The ledger records consumption and funding.
To reconcile a wallet, include its outstanding reservations. Eligible monthly
credits are spent first. A replacement grant cannot inherit an old hold.

The worker renews every second. PostgreSQL measures elapsed time from activation.
Each renewal charges newly completed seconds at the reserved rate and
replenishes the hold. Failure to fund a full lease fences the session and returns unused
credit. The last partial second rounds up once. Rejected starts cost nothing.
The session recovery job settles abandoned holds with the session transition.
For a stale worker it uses the last confirmed update and excludes downtime.
Settlement is capped by call end and the funded deadline.

A self-service tool authorization costs 1,000 micros. The task binding, debit
and ledger entry commit together after successful signing. Retries of the same
task cannot mint or charge twice. Paddle is outside both runtime paths.

## Infrastructure protection

Deploy the database baseline, OpenSIPS configuration and server together.
The private inbound SIP address includes a database-issued admission ID.
OpenSIPS needs permission to run the admission functions and access the
underlying tables. Restrict policy writes to operators.

Calls have no default billing deadline. The shortest configured
global, organization or provider ceiling wins. TURN credentials last at most
600 seconds. Operators can set organization ceilings in PostgreSQL.

```sql
INSERT INTO traffic_policies (scope, max_seconds)
VALUES ('org:<organization-uuid>', 900)
ON CONFLICT (scope) DO UPDATE SET max_seconds = EXCLUDED.max_seconds;
```

Replace the placeholder with the canonical UUID. Infrastructure spending
limits start disabled. Configure rates before enabling limits. Use scopes
`provider:inbound`, `provider:outbound`, `provider:turn`, `provider:runtime`
and `provider:model:<lowercase provider>`. Each model stage counts separately.
Use conservative USD microdollar bounds for setup and each authorized second.
Only include Kegryn expenses. For BYOC, quote media relay and network
costs and exclude customer carrier charges. A matching active organization
credential excludes the corresponding model stage. Models without a stored
credential ID use the operator rate. Runtime compute still counts.
For example, the following illustrative values allow $5 daily for TURN.

```sql
INSERT INTO traffic_policies
    (scope, setup_micros, second_micros, daily_micros)
VALUES ('provider:turn', 100, 5, 5000000);
```

Set daily_micros and monthly_micros on any scope. NULL removes a limit and
zero denies new commitments. Under an applicable limit, missing rates deny
admission. Earlier unpriced operations cannot be counted retroactively.
For calls with a deadline, reserve the whole duration. For open-ended calls,
reserve setup once and renew per-second costs in 60-second intervals.
The server starts trying to extend coverage 15 seconds before it expires.
An expired reservation blocks continued use. Keep the enforcement job running
on the server. TURN credentials retain their independent security lifetime.

Monitor `traffic_totals` for each UTC period. Commitments cover the
entire authorized interval in each period touched, even for failed dispatch
or early hangup. They never debit the customer wallet. Actual invoices can
exceed estimates if rates or utilization exceed the configured bounds.

For an emergency stop, run the following and set suspended back to false
only after investigating. Use an existing organization or provider scope
instead of global for a targeted stop.

```sql
UPDATE traffic_policies SET suspended = true WHERE scope = 'global';
```

New admissions check the policy before media allocation, outbound dispatch,
TURN credential issuance and worker startup. Active workers check on renewal.
The server polls outbound calls every second and requests dialog termination.
Already issued TURN credentials and allocations cannot be revoked by this
switch. Keep provider quotas and network-level emergency controls in place.
