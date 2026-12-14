-- name: CreateBillingContract :one
INSERT INTO billing_contracts (
    organization_id,
    starts_at,
    ends_at,
    concurrent_calls,
    seats,
    retention_days,
    runtime_second_micros,
    authorization_token_micros
)
SELECT
    sqlc.arg(organization_id)::uuid,
    sqlc.arg(starts_at)::timestamptz,
    sqlc.arg(ends_at)::timestamptz,
    sqlc.arg(concurrent_calls)::int,
    sqlc.arg(seats)::int,
    sqlc.arg(retention_days)::int,
    sqlc.arg(runtime_second_micros)::bigint,
    sqlc.arg(authorization_token_micros)::bigint
WHERE NOT EXISTS (
    SELECT 1 FROM billing_subscriptions
    WHERE organization_id = sqlc.arg(organization_id) AND status <> 'canceled'
)
AND NOT EXISTS (
    SELECT 1 FROM billing_checkouts
    WHERE organization_id = sqlc.arg(organization_id) AND closed_at IS NULL
)
RETURNING *;
