-- name: ReserveRecording :exec
INSERT INTO recordings (
    id, organization_id, call_id, status, source_path, storage_key, storage_integration_id
)
SELECT s.id, s.organization_id, s.call_id, 'reserved', sqlc.arg(source_path),
       sqlc.arg(storage_key), sqlc.arg(storage_integration_id)
FROM runtime_sessions s
WHERE s.id = sqlc.arg(id) AND s.organization_id = sqlc.arg(organization_id)
  AND s.state = 'starting'
ON CONFLICT (id) DO NOTHING;

-- name: StagedRecording :one
SELECT * FROM recordings WHERE id = sqlc.arg(id);

-- name: StartRecording :one
UPDATE recordings
SET status = 'recording', started_at = sqlc.arg(started_at)
WHERE id = sqlc.arg(id) AND status = 'reserved'
RETURNING *;

-- name: GetRecording :one
SELECT *
FROM recordings
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status <> 'deleted'
LIMIT 1;

-- name: GetRecordingIncludingDeleted :one
SELECT *
FROM recordings
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
LIMIT 1;

-- name: ListRecordingsForReconciliation :many
SELECT r.*
FROM recordings r
JOIN calls c ON c.id = r.call_id AND c.organization_id = r.organization_id
LEFT JOIN runtime_sessions s ON s.id = r.id AND s.organization_id = r.organization_id
WHERE r.status IN ('reserved', 'recording')
  AND (
      (c.state IN ('completed', 'failed', 'cancelled') AND c.updated_at <= sqlc.arg(updated_before))
      OR (s.state IN ('completed', 'failed', 'cancelled') AND s.ended_at <= sqlc.arg(updated_before))
  )
ORDER BY r.updated_at ASC
LIMIT sqlc.arg(batch_size);

-- name: MarkRecordingReadyForUpload :one
UPDATE recordings
SET status = 'uploading',
    stopped_at = COALESCE(stopped_at, sqlc.arg(stopped_at)),
    next_upload_at = NOW(),
    upload_error = NULL,
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status = 'recording'
RETURNING *;

-- name: ListRecordingsForUpload :many
WITH due AS (
    SELECT id
    FROM recordings
    WHERE status = 'uploading'
      AND source_path IS NOT NULL
      AND COALESCE(recordings.next_upload_at, NOW()) <= sqlc.arg(claimed_at)
    ORDER BY COALESCE(recordings.next_upload_at, recordings.updated_at), recordings.updated_at
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE SKIP LOCKED
)
UPDATE recordings AS r
SET next_upload_at = sqlc.arg(upload_lease_until),
    updated_at = NOW()
FROM due
WHERE r.id = due.id
RETURNING r.*;

-- name: RetryRecordingUpload :one
UPDATE recordings
SET upload_attempts = upload_attempts + 1,
    upload_error = sqlc.arg(upload_error),
    next_upload_at = sqlc.arg(next_upload_at),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'uploading'
  AND next_upload_at IS NOT DISTINCT FROM sqlc.narg(lease)::timestamptz
RETURNING *;

-- name: CompleteRecording :one
UPDATE recordings
SET
    status = 'completed',
    file_size_bytes = COALESCE(sqlc.narg(file_size_bytes), file_size_bytes),
    format = COALESCE(sqlc.narg(format), format),
    duration_seconds = COALESCE(sqlc.narg(duration_seconds), duration_seconds),
    upload_error = NULL,
    next_upload_at = NULL,
    completed_at = COALESCE(completed_at, NOW()),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status = 'uploading'
  AND storage_key IS NOT NULL
  AND next_upload_at IS NOT DISTINCT FROM sqlc.narg(lease)::timestamptz
RETURNING *;

-- name: FailRecording :one
UPDATE recordings
SET
    status = 'failed',
    completed_at = COALESCE(completed_at, NOW()),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status IN ('reserved', 'recording', 'uploading')
  AND next_upload_at IS NOT DISTINCT FROM sqlc.narg(lease)::timestamptz
RETURNING *;

-- name: ListRecordings :many
SELECT *
FROM recordings
WHERE organization_id = sqlc.arg(organization_id)
  AND status <> 'deleted'
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(call_id)::uuid IS NULL OR call_id = sqlc.narg(call_id)::uuid)
  AND (sqlc.narg(created_from)::timestamptz IS NULL OR created_at >= sqlc.narg(created_from)::timestamptz)
  AND (sqlc.narg(created_before)::timestamptz IS NULL OR created_at < sqlc.narg(created_before)::timestamptz)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:asc' THEN created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:desc' THEN created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:asc' THEN status END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:desc' THEN status END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(page_limit)
OFFSET sqlc.arg(page_offset);

-- name: DeleteRecording :one
UPDATE recordings
SET
    status = 'deleted',
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status <> 'deleted'
RETURNING *;

