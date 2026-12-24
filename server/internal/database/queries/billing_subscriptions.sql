-- name: UpsertBillingSubscription :one
INSERT INTO billing_subscriptions (
    paddle_subscription_id,
    organization_id,
    paddle_product_id,
    paddle_price_id,
    plan_code,
    extra_lines,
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
    sqlc.arg(extra_lines),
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
    extra_lines = EXCLUDED.extra_lines,
    funded_lines = CASE
        WHEN billing_subscriptions.period_end IS DISTINCT FROM EXCLUDED.period_end THEN 0
        ELSE LEAST(billing_subscriptions.funded_lines, EXCLUDED.extra_lines)
    END,
    lines_reduced_at = CASE
        WHEN billing_subscriptions.period_end IS DISTINCT FROM EXCLUDED.period_end THEN NULL
        WHEN EXCLUDED.extra_lines < billing_subscriptions.extra_lines THEN EXCLUDED.provider_updated_at
        ELSE billing_subscriptions.lines_reduced_at
    END,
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
-- Share the organization admission fence with plan changes and line payments.
-- NO KEY UPDATE permits foreign-key checks during reservation settlement.
SELECT a.organization_id
FROM billing_subscriptions s
JOIN billing_accounts a ON a.organization_id = s.organization_id
JOIN organizations o ON o.id = a.organization_id
WHERE s.paddle_subscription_id = sqlc.arg(subscription_id)
  AND a.paddle_customer_id = sqlc.arg(customer_id)::text
FOR NO KEY UPDATE OF a, o;

-- name: GetBillingEntitlements :one
SELECT
    CASE WHEN s.status = 'active'
        AND s.period_end = b.last_grant_end
        AND s.period_start <= sqlc.arg(as_of)::timestamptz
        AND s.period_end > sqlc.arg(as_of)::timestamptz
        AND NOT EXISTS (
            SELECT 1 FROM billing_funding lf
            WHERE lf.organization_id = o.id
              AND lf.subscription_id = s.paddle_subscription_id
              AND lf.period_end = s.period_end
              AND lf.line_quantity > 0
              AND (lf.lines_reversed OR lf.disputed OR lf.payment_mismatch)
        ) THEN s.funded_lines ELSE 0 END::int AS extra_lines,
    COALESCE(c.concurrent_calls, 0)::int AS concurrent_calls,
    COALESCE(c.seats, 0)::int AS seats,
    COALESCE(c.retention_days, 0)::int AS retention_days,
    COALESCE(c.runtime_second_micros, 0)::bigint AS runtime_second_micros,
    COALESCE(c.authorization_token_micros, 0)::bigint AS authorization_token_micros,
    (o.status = 'active' AND o.deleted_at IS NULL)::boolean AS enabled,
    CASE
        WHEN c.organization_id IS NOT NULL THEN 'sovereign'
        WHEN s.plan_code = 'shield' AND (
            b.paid_price_id <> s.paddle_price_id OR EXISTS (
                SELECT 1
                FROM billing_funding f
                WHERE f.organization_id = o.id
                  AND f.period_end = b.last_grant_end
                  AND f.subscription_id = s.paddle_subscription_id
                  AND f.is_upgrade
                  AND f.reversed_micros = f.granted_micros
            )
        ) THEN 'core'
        ELSE COALESCE(s.plan_code, 'sandbox')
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
LEFT JOIN billing_wallets b ON b.organization_id = o.id
    AND b.paid_subscription_id = s.paddle_subscription_id
    AND (b.paid_price_id = s.paddle_price_id OR s.plan_code = 'shield')
    AND NOT EXISTS (
        SELECT 1
        FROM billing_funding f
        WHERE f.organization_id = o.id
          AND f.subscription_id = s.paddle_subscription_id
          AND f.period_end = b.last_grant_end
          AND NOT f.is_upgrade
          AND f.granted_micros > 0
          AND f.reversed_micros = f.granted_micros
    )
WHERE o.id = sqlc.arg(organization_id);

-- name: MarkBillingRenewalFailed :execrows
UPDATE billing_subscriptions
SET
    failed_period_start = sqlc.arg(period_start)
WHERE paddle_subscription_id = sqlc.arg(subscription_id)
  AND (failed_period_start IS NULL OR failed_period_start < sqlc.arg(period_start))
  AND EXISTS (
    SELECT 1
    FROM billing_wallets b
    WHERE b.paid_subscription_id = billing_subscriptions.paddle_subscription_id
      AND b.last_grant_end = sqlc.arg(period_start)
);

-- name: FundConcurrencyLines :execrows
UPDATE billing_subscriptions
SET funded_lines = sqlc.arg(quantity)
WHERE paddle_subscription_id = sqlc.arg(subscription_id)
  AND organization_id = sqlc.arg(organization_id)
  AND period_end = sqlc.arg(period_end)::timestamptz
  AND plan_code IN ('core', 'shield')
  AND status = 'active'
  AND extra_lines >= sqlc.arg(quantity);

-- name: TryBillingSubscriptionChange :one
-- Serialize Paddle read/modify/write commands without blocking webhook or admission locks.
SELECT pg_try_advisory_xact_lock(
    hashtextextended('billing:subscription:' || sqlc.arg(organization_id)::uuid::text, 0)
)::boolean AS acquired;
