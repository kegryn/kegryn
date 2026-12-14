-- name: CreateBillingCreditBalance :one
INSERT INTO billing_credit_balances (organization_id)
VALUES (sqlc.arg(organization_id))
ON CONFLICT (organization_id) DO NOTHING
RETURNING *;

-- name: GetBillingCreditBalance :one
SELECT *
FROM billing_credit_balances
WHERE organization_id = sqlc.arg(organization_id);

-- name: LockBillingCreditBalance :one
SELECT *
FROM billing_credit_balances
WHERE organization_id = sqlc.arg(organization_id)
FOR UPDATE;

-- name: UpdateBillingCreditBalance :one
UPDATE billing_credit_balances
SET
    prepaid_micros = sqlc.arg(prepaid_micros),
    monthly_micros = sqlc.arg(monthly_micros),
    monthly_expires_at = sqlc.narg(monthly_expires_at)
WHERE organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: GrantBillingCredits :exec
UPDATE billing_credit_balances
SET monthly_micros = GREATEST(0, sqlc.arg(amount)::bigint - monthly_debt),
    monthly_debt = GREATEST(0, monthly_debt - sqlc.arg(amount)::bigint),
    monthly_expires_at = sqlc.arg(period_end)::timestamptz,
    last_grant_end = sqlc.arg(period_end)::timestamptz,
    paid_subscription_id = sqlc.arg(subscription_id)::text,
    paid_price_id = sqlc.arg(price_id)::text
WHERE organization_id = sqlc.arg(organization_id);

-- name: DebitBillingCredits :exec
UPDATE billing_credit_balances
SET monthly_micros = monthly_micros - sqlc.arg(monthly)::bigint,
    prepaid_micros = prepaid_micros - sqlc.arg(prepaid)::bigint
WHERE organization_id = sqlc.arg(organization_id);

-- name: BillingSpendingState :one
SELECT statement_timestamp()::timestamptz AS observed_at,
    EXISTS (SELECT 1 FROM billing_funding WHERE organization_id = $1 AND disputed) AS disputed;
