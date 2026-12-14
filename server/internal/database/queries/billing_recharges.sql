-- name: BeginBillingRecharge :one
INSERT INTO billing_recharges (
    organization_id,
    subscription_id,
    customer_id,
    product_id,
    amount_micros
)
SELECT
    b.organization_id,
    s.paddle_subscription_id,
    a.paddle_customer_id,
    sqlc.arg(product_id),
    b.recharge_micros
FROM billing_credit_balances b
JOIN billing_accounts a ON a.organization_id = b.organization_id
JOIN billing_subscriptions s ON s.organization_id = b.organization_id
WHERE b.organization_id = sqlc.arg(organization_id)
  AND s.paddle_subscription_id = b.recharge_subscription_id
  AND s.status = 'active'
  AND s.scheduled_action IS NULL
  AND a.paddle_customer_id IS NOT NULL
  AND b.recharge_micros + (
      SELECT COALESCE(SUM(amount_micros), 0)
      FROM billing_recharges
      WHERE organization_id = b.organization_id
        AND created_at >= date_trunc('month', statement_timestamp(), 'UTC')
        AND status <> 'failed'
  ) <= b.recharge_limit_micros
ON CONFLICT DO NOTHING
RETURNING *;

-- name: LockBillingRecharge :one
SELECT *
FROM billing_recharges
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: LatestBillingRecharge :one
SELECT *
FROM billing_recharges
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY created_at DESC
LIMIT 1;

-- name: SetBillingRechargeStatus :exec
UPDATE billing_recharges
SET
    status = sqlc.arg(status),
    transaction_id = COALESCE(sqlc.narg(transaction_id), transaction_id),
    updated_at = statement_timestamp()
WHERE id = sqlc.arg(id)
  AND status <> 'completed';

-- name: StaleBillingRecharges :many
SELECT *
FROM billing_recharges
WHERE status = 'pending'
  AND created_at < statement_timestamp() - INTERVAL '10 minutes'
ORDER BY created_at
LIMIT 25
FOR UPDATE SKIP LOCKED;
