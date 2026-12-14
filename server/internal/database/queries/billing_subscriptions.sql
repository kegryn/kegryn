-- name: UpsertBillingSubscription :one
INSERT INTO billing_subscriptions (
    paddle_subscription_id, organization_id, paddle_product_id, paddle_price_id,
    plan_code, status, period_start, period_end, provider_updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (paddle_subscription_id) DO UPDATE
SET paddle_product_id = EXCLUDED.paddle_product_id,
    paddle_price_id = EXCLUDED.paddle_price_id,
    plan_code = EXCLUDED.plan_code,
    status = EXCLUDED.status,
    period_start = EXCLUDED.period_start,
    period_end = EXCLUDED.period_end,
    provider_updated_at = EXCLUDED.provider_updated_at
WHERE billing_subscriptions.organization_id = EXCLUDED.organization_id
  AND billing_subscriptions.provider_updated_at < EXCLUDED.provider_updated_at
RETURNING *;

-- name: GetCurrentBillingSubscription :one
SELECT * FROM billing_subscriptions
WHERE organization_id = $1 AND status <> 'canceled';

-- name: GetBillingSubscriptionByPaddleID :one
SELECT * FROM billing_subscriptions WHERE paddle_subscription_id = $1;
