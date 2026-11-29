-- name: CreateOutboxEvent :one
INSERT INTO outbox_events (
    subject,
    aggregate_type,
    aggregate_id,
    payload,
    headers
)
VALUES (
    sqlc.arg(subject),
    sqlc.arg(aggregate_type),
    sqlc.arg(aggregate_id),
    sqlc.arg(payload),
    COALESCE(sqlc.narg(headers), '{}'::jsonb)
)
RETURNING *;

-- name: ClaimOutboxEvents :many
WITH candidates AS (
    SELECT id
    FROM outbox_events
    WHERE published_at IS NULL
      AND failed_at IS NULL
      AND available_at <= NOW()
      AND (locked_until IS NULL OR locked_until <= NOW())
    ORDER BY available_at ASC, created_at ASC
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE SKIP LOCKED
)
UPDATE outbox_events AS event
SET
    locked_at = NOW(),
    locked_until = sqlc.arg(locked_until),
    locked_by = sqlc.arg(worker_id),
    attempts = event.attempts + 1
FROM candidates
WHERE event.id = candidates.id
RETURNING event.*;

-- name: MarkOutboxEventPublished :execrows
UPDATE outbox_events
SET
    published_at = NOW(),
    last_error = NULL,
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL
WHERE id = sqlc.arg(id)
  AND published_at IS NULL
  AND failed_at IS NULL
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: RetryOutboxEvent :execrows
UPDATE outbox_events
SET
    available_at = sqlc.arg(available_at),
    last_error = sqlc.arg(last_error),
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL
WHERE id = sqlc.arg(id)
  AND published_at IS NULL
  AND failed_at IS NULL
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: FailOutboxEvent :execrows
UPDATE outbox_events
SET
    failed_at = NOW(),
    last_error = sqlc.arg(last_error),
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL
WHERE id = sqlc.arg(id)
  AND published_at IS NULL
  AND failed_at IS NULL
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: ReleaseOutboxEvent :execrows
UPDATE outbox_events
SET
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL
WHERE id = sqlc.arg(id)
  AND published_at IS NULL
  AND failed_at IS NULL
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: MarkEventProcessed :execrows
INSERT INTO processed_events (
    consumer_name,
    event_id
)
VALUES (
    sqlc.arg(consumer_name),
    sqlc.arg(event_id)
)
ON CONFLICT (consumer_name, event_id) DO NOTHING;

-- name: DeleteProcessedEventsBefore :execrows
DELETE FROM processed_events
WHERE processed_at < sqlc.arg(processed_before);

-- name: DeletePublishedOutboxEventsBefore :execrows
DELETE FROM outbox_events
WHERE published_at IS NOT NULL
  AND published_at < sqlc.arg(published_before);
