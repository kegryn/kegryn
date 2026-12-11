-- name: CreateStorageIntegration :one
INSERT INTO storage_integrations (
    id, organization_id, name, endpoint_url, region, bucket, object_prefix,
    access_key_id, secret_access_key_ciphertext, use_path_style
) VALUES (
    sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(endpoint_url),
    sqlc.arg(region), sqlc.arg(bucket), sqlc.arg(object_prefix),
    sqlc.arg(access_key_id), sqlc.arg(secret_access_key_ciphertext), sqlc.arg(use_path_style)
)
RETURNING *;

-- name: ListStorageIntegrations :many
SELECT id, name, endpoint_url, region, bucket, object_prefix, use_path_style, status, created_at, updated_at
FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY created_at DESC, id DESC;

-- name: GetStorageIntegration :one
SELECT *
FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: LockStorageOrganization :one
SELECT id FROM organizations
WHERE id = sqlc.arg(organization_id) AND status = 'active' AND deleted_at IS NULL
FOR UPDATE;

-- name: RetireActiveStorageIntegration :exec
UPDATE storage_integrations
SET status = 'retired'
WHERE organization_id = sqlc.arg(organization_id) AND status = 'active' AND id <> sqlc.arg(id);

-- name: UpdateStorageIntegration :one
UPDATE storage_integrations
SET name = COALESCE(sqlc.narg(name), name),
    access_key_id = COALESCE(sqlc.narg(access_key_id), access_key_id),
    secret_access_key_ciphertext = COALESCE(sqlc.narg(secret_access_key_ciphertext), secret_access_key_ciphertext),
    status = CASE WHEN sqlc.arg(make_active)::boolean THEN 'active' ELSE status END
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND updated_at = sqlc.arg(expected_updated_at)
RETURNING *;

-- name: DeleteStorageIntegration :one
DELETE FROM storage_integrations
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id)
RETURNING id;
