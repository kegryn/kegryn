-- name: ClaimBillingReplay :one
INSERT INTO billing_replay (singleton, next_run)
VALUES (true, statement_timestamp() + INTERVAL '1 minute')
ON CONFLICT (singleton) DO UPDATE
SET next_run = EXCLUDED.next_run
WHERE billing_replay.next_run <= statement_timestamp()
RETURNING after_id;

-- name: AdvanceBillingReplay :execrows
UPDATE billing_replay
SET after_id = sqlc.arg(next_id)
WHERE after_id = sqlc.arg(previous_id);
