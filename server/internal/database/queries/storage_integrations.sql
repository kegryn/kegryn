-- name: CreateStorageIntegration :one
INSERT INTO storage_integrations (
    id, organization_id, name, endpoint_url, region, bucket, object_prefix,
    access_key_id, secret_access_key_ciphertext, kms_key_id, record_calls, use_path_style, status
) VALUES (
    sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(endpoint_url),
    sqlc.arg(region), sqlc.arg(bucket), sqlc.arg(object_prefix),
    sqlc.arg(access_key_id), sqlc.arg(secret_access_key_ciphertext),
    sqlc.arg(kms_key_id), sqlc.arg(record_calls), sqlc.arg(use_path_style), 'active'
)
RETURNING *;

-- name: ListStorageIntegrations :many
SELECT id, name, endpoint_url, region, bucket, object_prefix, kms_key_id, record_calls, use_path_style, status, created_at, updated_at
FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY created_at DESC, id DESC;

-- name: GetStorageIntegration :one
SELECT *
FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: LockActiveStorageIntegration :one
SELECT id FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND updated_at = sqlc.arg(expected_updated_at)
  AND status = 'active'
FOR UPDATE;

-- name: LockStorageOrganization :one
SELECT id FROM organizations
WHERE id = sqlc.arg(organization_id) AND status = 'active' AND deleted_at IS NULL
FOR UPDATE;

-- name: RetireActiveStorageIntegration :exec
UPDATE storage_integrations
SET status = 'retired'
WHERE organization_id = sqlc.arg(organization_id) AND status = 'active' AND id <> sqlc.arg(id);

-- name: RotateStorageIntegrationCredentials :one
UPDATE storage_integrations
SET access_key_id = sqlc.arg(access_key_id),
    secret_access_key_ciphertext = sqlc.arg(secret_access_key_ciphertext)
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND updated_at = sqlc.arg(expected_updated_at)
RETURNING id;

-- name: SetRecordingPolicy :one
UPDATE storage_integrations
SET record_calls = sqlc.arg(record_calls)
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: RecordingDestination :one
SELECT id, kms_key_id
FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id)
  AND status = 'active'
  AND record_calls
FOR SHARE;
