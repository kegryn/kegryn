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

## Runtime boundary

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

The HTTP checkout and webhook endpoints are registered. Runtime and token
issuance still need to call these services before production enforcement.

## Testing

Set `BILLING_TEST_DATABASE_URL` to a disposable PostgreSQL database with
extension privileges and run `go test -count=1 ./internal/billing/...` from
the server directory. The integration test creates a private schema and
runs the Paddle Go SDK against a local HTTP test server. No Paddle credentials are needed.
