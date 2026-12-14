-- name: SummarizeBillingReservations :one
SELECT
    COALESCE(SUM(monthly_micros), 0)::bigint AS monthly,
    COALESCE(SUM(prepaid_micros), 0)::bigint AS prepaid,
    COUNT(*) AS calls,
    statement_timestamp()::timestamptz AS observed_at
FROM billing_reservations
WHERE organization_id = sqlc.arg(organization_id)
AND expires_at > statement_timestamp();

-- name: CreateBillingReservation :exec
INSERT INTO billing_reservations (organization_id, call_id, monthly_micros, prepaid_micros, expires_at)
VALUES (sqlc.arg(organization_id), sqlc.arg(call_id), sqlc.arg(monthly_micros),
        sqlc.arg(prepaid_micros), sqlc.arg(expires_at));

-- name: ReleaseExpiredBillingReservation :exec
DELETE FROM billing_reservations
WHERE organization_id = sqlc.arg(organization_id)
AND call_id = sqlc.arg(call_id)
AND expires_at <= clock_timestamp();

-- name: ReleaseExpiredBillingReservations :exec
DELETE FROM billing_reservations WHERE expires_at <= now();

-- name: ConsumeBillingReservation :one
DELETE FROM billing_reservations
WHERE organization_id = sqlc.arg(organization_id)
AND call_id = sqlc.arg(call_id)
AND expires_at > sqlc.arg(observed_at)
RETURNING monthly_micros, prepaid_micros;
