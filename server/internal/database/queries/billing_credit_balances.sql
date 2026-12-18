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
SET
    monthly_micros = GREATEST(0, sqlc.arg(amount)::bigint - monthly_debt),
    monthly_debt = GREATEST(0, monthly_debt - sqlc.arg(amount)::bigint),
    monthly_expires_at = sqlc.arg(period_end)::timestamptz,
    last_grant_end = sqlc.arg(period_end)::timestamptz,
    paid_subscription_id = sqlc.arg(subscription_id)::text,
    paid_price_id = sqlc.arg(price_id)::text
WHERE organization_id = sqlc.arg(organization_id);

-- name: DebitBillingCredits :exec
UPDATE billing_credit_balances
SET
    monthly_micros = monthly_micros - sqlc.arg(monthly)::bigint,
    prepaid_micros = prepaid_micros - sqlc.arg(prepaid)::bigint
WHERE organization_id = sqlc.arg(organization_id);

-- name: AddBillingCredits :execrows
UPDATE billing_credit_balances
SET
    prepaid_micros = GREATEST(0, prepaid_micros - prepaid_debt + sqlc.arg(prepaid)::bigint),
    prepaid_debt = GREATEST(0, prepaid_debt - prepaid_micros - sqlc.arg(prepaid)::bigint),
    monthly_micros = GREATEST(0, monthly_micros - monthly_debt + sqlc.arg(monthly)::bigint),
    monthly_debt = GREATEST(0, monthly_debt - monthly_micros - sqlc.arg(monthly)::bigint)
WHERE organization_id = sqlc.arg(organization_id);

-- name: ChangeFundedPrice :execrows
UPDATE billing_credit_balances
SET
    paid_price_id = sqlc.arg(price_id)::text
WHERE organization_id = sqlc.arg(organization_id)
  AND paid_subscription_id = sqlc.arg(subscription_id)::text
  AND paid_price_id = sqlc.arg(previous_price)::text
  AND last_grant_end = sqlc.arg(period_end)::timestamptz;

-- name: ConfigureBillingRecharge :exec
UPDATE billing_credit_balances
SET
    threshold_micros = sqlc.arg(threshold_micros),
    recharge_micros = sqlc.arg(recharge_micros),
    recharge_limit_micros = sqlc.arg(recharge_limit_micros),
    recharge_subscription_id = sqlc.narg(recharge_subscription_id),
    checked_at = NULL
WHERE organization_id = sqlc.arg(organization_id);

-- name: TrackBillingSpend :exec
UPDATE billing_credit_balances
SET
    daily_spent_micros = sqlc.arg(cost)::bigint + CASE
        WHEN usage_day = (statement_timestamp() AT TIME ZONE 'UTC')::date
        THEN daily_spent_micros ELSE 0 END,
    usage_day = (statement_timestamp() AT TIME ZONE 'UTC')::date,
    spent_micros = sqlc.arg(cost)::bigint + CASE
        WHEN usage_month = date_trunc('month', statement_timestamp() AT TIME ZONE 'UTC')::date
        THEN spent_micros ELSE 0 END,
    usage_month = date_trunc('month', statement_timestamp() AT TIME ZONE 'UTC')::date
WHERE organization_id = sqlc.arg(organization_id);

-- name: NextBillingWallet :one
SELECT *
FROM billing_credit_balances
WHERE checked_at IS NULL OR checked_at < statement_timestamp() - INTERVAL '30 seconds'
ORDER BY checked_at NULLS FIRST, organization_id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: ObserveBillingWallet :exec
UPDATE billing_credit_balances
SET
    low_balance = sqlc.arg(low_balance),
    ledger_mismatch = sqlc.arg(ledger_mismatch),
    checked_at = statement_timestamp(),
    audited_at = CASE WHEN sqlc.arg(audited)::boolean THEN statement_timestamp() ELSE audited_at END
WHERE organization_id = sqlc.arg(organization_id);

-- name: DisableBillingRecharge :exec
UPDATE billing_credit_balances
SET recharge_subscription_id = NULL
WHERE organization_id = sqlc.arg(organization_id)
  AND recharge_subscription_id = sqlc.arg(subscription_id)::text;

-- name: UpdateBillingLimits :exec
UPDATE billing_credit_balances
SET
    daily_limit_micros = COALESCE(sqlc.narg(daily_limit_micros)::bigint, daily_limit_micros),
    usage_limit_micros = COALESCE(sqlc.narg(monthly_limit_micros)::bigint, usage_limit_micros),
    max_call_seconds = COALESCE(sqlc.narg(max_call_seconds)::integer, max_call_seconds)
WHERE organization_id = sqlc.arg(organization_id);
