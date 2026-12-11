-- name: CreateRecording :one
INSERT INTO recordings (
    organization_id,
    call_id,
    status,
    source_path,
    file_size_bytes,
    format,
    started_at
) VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(call_id),
    COALESCE(sqlc.narg(status), 'recording'),
    sqlc.narg(source_path),
    sqlc.narg(file_size_bytes),
    sqlc.narg(format),
    COALESCE(sqlc.narg(started_at), NOW())
)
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

-- name: GetRecordingByCallStorageKey :one
SELECT *
FROM recordings
WHERE call_id = sqlc.arg(call_id)
  AND source_path = sqlc.arg(source_path)
LIMIT 1;

-- name: ListCallRecordings :many
SELECT *
FROM recordings
WHERE organization_id = sqlc.arg(organization_id)
  AND call_id = sqlc.arg(call_id)
  AND status <> 'deleted'
ORDER BY created_at DESC;

-- name: ListRecordingsForReconciliation :many
SELECT r.*
FROM recordings r
JOIN calls c ON c.id = r.call_id
WHERE r.status = 'recording'
  AND c.state IN ('completed', 'failed', 'cancelled')
  AND r.updated_at <= sqlc.arg(updated_before)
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
RETURNING *;

-- name: PinRecordingUpload :one
UPDATE recordings AS r
SET storage_key = sqlc.arg(storage_key),
    storage_integration_id = s.id,
    updated_at = NOW()
FROM storage_integrations AS s
WHERE r.organization_id = sqlc.arg(organization_id)
  AND r.id = sqlc.arg(id)
  AND r.status = 'uploading'
  AND r.storage_integration_id IS NULL
  AND r.storage_key IS NULL
  AND s.organization_id = r.organization_id
  AND s.status = 'active'
  AND length(btrim(sqlc.arg(storage_key)::text)) > 0
RETURNING r.*;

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
RETURNING *;

-- name: FailRecording :one
UPDATE recordings
SET
    status = 'failed',
    completed_at = COALESCE(completed_at, NOW()),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status IN ('recording', 'uploading')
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
ORDER BY created_at DESC, id DESC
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

