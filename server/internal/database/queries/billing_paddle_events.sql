-- name: ClaimBillingPaddleEvent :execrows
INSERT INTO billing_paddle_events (event_id, event_type)
VALUES (sqlc.arg(event_id), sqlc.arg(event_type))
ON CONFLICT (event_id) DO UPDATE
SET
    processed_at = statement_timestamp(),
    retry_payload = NULL,
    retry_at = NULL
WHERE billing_paddle_events.processed_at IS NULL;

-- name: DeferBillingEvent :exec
INSERT INTO billing_paddle_events (
    event_id,
    event_type,
    processed_at,
    retry_payload,
    retry_at
)
VALUES (
    sqlc.arg(event_id),
    sqlc.arg(event_type),
    NULL,
    sqlc.arg(payload)::jsonb,
    statement_timestamp() + INTERVAL '1 minute'
)
ON CONFLICT (event_id) DO UPDATE
SET retry_at = EXCLUDED.retry_at
WHERE billing_paddle_events.processed_at IS NULL;

-- name: PendingBillingEvents :many
SELECT retry_payload
FROM billing_paddle_events
WHERE processed_at IS NULL
  AND retry_at <= statement_timestamp()
ORDER BY retry_at, event_id
LIMIT 100;
