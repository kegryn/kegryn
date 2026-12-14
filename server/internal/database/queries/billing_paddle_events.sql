-- name: ClaimBillingPaddleEvent :execrows
INSERT INTO billing_paddle_events (event_id, event_type)
VALUES (sqlc.arg(event_id), sqlc.arg(event_type))
ON CONFLICT (event_id) DO NOTHING;
