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
    scheduled_action,
    scheduled_at,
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
    sqlc.narg(scheduled_action),
    sqlc.narg(scheduled_at),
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
    scheduled_action = EXCLUDED.scheduled_action,
    scheduled_at = EXCLUDED.scheduled_at,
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
    COALESCE(c.concurrent_calls, 0)::int AS concurrent_calls,
    COALESCE(c.seats, 0)::int AS seats,
    COALESCE(c.retention_days, 0)::int AS retention_days,
    COALESCE(c.runtime_second_micros, 0)::bigint AS runtime_second_micros,
    COALESCE(c.authorization_token_micros, 0)::bigint AS authorization_token_micros,
    (o.status = 'active' AND o.deleted_at IS NULL)::boolean AS enabled,
    CASE
        WHEN c.organization_id IS NOT NULL THEN 'enterprise'
        WHEN s.plan_code = 'growth' AND (
            b.paid_price_id <> s.paddle_price_id OR EXISTS (
                SELECT 1
                FROM billing_funding f
                WHERE f.organization_id = o.id
                  AND f.period_end = b.last_grant_end
                  AND f.subscription_id = s.paddle_subscription_id
                  AND f.is_upgrade
                  AND f.reversed_micros = f.granted_micros
            )
        ) THEN 'starter'
        ELSE COALESCE(s.plan_code, 'developer')
    END::text AS plan_code,
    COALESCE(s.status, '')::text AS status,
    s.period_start,
    s.period_end,
    s.scheduled_action,
    s.scheduled_at,
    s.failed_period_start,
    b.last_grant_end
FROM organizations o
LEFT JOIN billing_contracts c ON c.organization_id = o.id
    AND c.starts_at <= sqlc.arg(as_of)::timestamptz
    AND c.ends_at > sqlc.arg(as_of)::timestamptz
LEFT JOIN billing_subscriptions s ON s.organization_id = o.id AND s.status <> 'canceled'
LEFT JOIN billing_credit_balances b ON b.organization_id = o.id
    AND b.paid_subscription_id = s.paddle_subscription_id
    AND (b.paid_price_id = s.paddle_price_id OR s.plan_code = 'growth')
    AND NOT EXISTS (
        SELECT 1
        FROM billing_funding f
        WHERE f.organization_id = o.id
          AND f.subscription_id = s.paddle_subscription_id
          AND f.period_end = b.last_grant_end
          AND NOT f.is_upgrade
          AND f.reversed_micros = f.granted_micros
    )
WHERE o.id = sqlc.arg(organization_id);

-- name: MarkBillingRenewalFailed :exec
UPDATE billing_subscriptions
SET
    failed_period_start = sqlc.arg(period_start)
WHERE paddle_subscription_id = sqlc.arg(subscription_id)
  AND (failed_period_start IS NULL OR failed_period_start < sqlc.arg(period_start))
  AND EXISTS (
    SELECT 1
    FROM billing_credit_balances b
    WHERE b.paid_subscription_id = billing_subscriptions.paddle_subscription_id
      AND b.last_grant_end = sqlc.arg(period_start)
);
