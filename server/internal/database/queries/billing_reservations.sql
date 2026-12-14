-- name: CreateBillingReservation :exec
INSERT INTO billing_reservations (organization_id, call_id, monthly_micros, prepaid_micros, expires_at, grant_end, charged_seconds)
VALUES ($1,$2,$3,$4,$5,$6,$7);

-- name: TakeBillingReservation :one
DELETE FROM billing_reservations WHERE organization_id = $1 AND call_id = $2
RETURNING *;

-- name: GetBillingClock :one
SELECT statement_timestamp()::timestamptz AS observed_at;

-- name: GetBillingCallEnd :one
SELECT ended_at FROM calls WHERE organization_id = $1 AND id = $2;
