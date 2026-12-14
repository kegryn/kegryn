-- name: CreateBillingReservation :exec
INSERT INTO billing_reservations (
    organization_id,
    call_id,
    monthly_micros,
    prepaid_micros,
    expires_at,
    grant_end,
    unit_price_micros,
    charged_seconds
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(call_id),
    sqlc.arg(monthly_micros),
    sqlc.arg(prepaid_micros),
    sqlc.arg(expires_at),
    sqlc.narg(grant_end),
    sqlc.arg(unit_price_micros),
    sqlc.arg(charged_seconds)
);

-- name: TakeBillingReservation :one
DELETE FROM billing_reservations
WHERE organization_id = sqlc.arg(organization_id)
  AND call_id = sqlc.arg(call_id)
RETURNING *;

-- name: GetBillingClock :one
SELECT statement_timestamp()::timestamptz AS observed_at;

-- name: BillingHeldMicros :one
SELECT COALESCE(SUM(monthly_micros + prepaid_micros), 0)::bigint AS held
FROM billing_reservations
WHERE organization_id = sqlc.arg(organization_id);
