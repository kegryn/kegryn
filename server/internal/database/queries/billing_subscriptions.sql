-- name: UpsertBillingSubscription :one
INSERT INTO billing_subscriptions (
    paddle_subscription_id,
    organization_id,
    paddle_product_id,
    paddle_price_id,
    plan_code,
    status,
    period_start,
    period_end,
    provider_updated_at
)
VALUES (
    sqlc.arg(paddle_subscription_id),
    sqlc.arg(organization_id),
    sqlc.arg(paddle_product_id),
    sqlc.arg(paddle_price_id),
    sqlc.arg(plan_code),
    sqlc.arg(status),
    sqlc.narg(period_start),
    sqlc.narg(period_end),
    sqlc.arg(provider_updated_at)
)
ON CONFLICT (paddle_subscription_id) DO UPDATE
SET
    paddle_product_id = EXCLUDED.paddle_product_id,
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
SELECT *
FROM billing_subscriptions
WHERE organization_id = sqlc.arg(organization_id)
AND status <> 'canceled';

-- name: GetBillingSubscriptionByPaddleID :one
SELECT *
FROM billing_subscriptions
WHERE paddle_subscription_id = sqlc.arg(paddle_subscription_id);

-- name: LockBillingSubscriptionOwner :one
SELECT a.organization_id
FROM billing_subscriptions s
JOIN billing_accounts a ON a.organization_id = s.organization_id
WHERE s.paddle_subscription_id = sqlc.arg(subscription_id)
AND a.paddle_customer_id = sqlc.arg(customer_id)::text
FOR UPDATE OF a;

-- name: GetBillingEntitlements :one
SELECT
    (o.status = 'active' AND o.deleted_at IS NULL)::boolean AS enabled,
    COALESCE(s.plan_code, 'developer')::text AS plan_code,
    COALESCE(s.status, '')::text AS status,
    s.period_start,
    s.period_end,
    b.last_grant_end
FROM organizations o
LEFT JOIN billing_subscriptions s ON s.organization_id = o.id AND s.status <> 'canceled'
LEFT JOIN billing_credit_balances b ON b.organization_id = o.id
    AND b.paid_subscription_id = s.paddle_subscription_id
    AND b.paid_price_id = s.paddle_price_id
WHERE o.id = sqlc.arg(organization_id);
