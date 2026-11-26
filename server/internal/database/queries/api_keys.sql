-- name: CreateAPIKey :one
INSERT INTO api_keys (
    tenant_id,
    created_by,
    name,
    key_prefix,
    key_hash,
    expires_at
)
SELECT
    sqlc.arg(tenant_id),
    u.id,
    sqlc.arg(name),
    sqlc.arg(key_prefix),
    sqlc.arg(key_hash),
    sqlc.narg(expires_at)
FROM users AS u
INNER JOIN tenant_members AS tm
    ON tm.user_id = u.id
WHERE u.identity_issuer = sqlc.arg(identity_issuer)
  AND u.identity_subject = sqlc.arg(identity_subject)
  AND tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.role IN ('owner', 'admin')
RETURNING *;

-- name: GetActiveAPIKeyByHash :one
SELECT k.*
FROM api_keys AS k
INNER JOIN tenants AS t ON t.id = k.tenant_id
WHERE k.key_hash = sqlc.arg(key_hash)
  AND t.status = 'active'
  AND (k.expires_at IS NULL OR k.expires_at > NOW())
LIMIT 1;

-- name: ListAPIKeys :many
SELECT k.*
FROM api_keys AS k
INNER JOIN tenants AS t ON t.id = k.tenant_id
WHERE k.tenant_id = sqlc.arg(tenant_id)
  AND t.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS tm
      INNER JOIN users AS u ON u.id = tm.user_id
      WHERE tm.tenant_id = k.tenant_id
        AND tm.role IN ('owner', 'admin')
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY k.created_at DESC;

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = NOW(), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: DeleteAPIKey :execrows
DELETE FROM api_keys AS k
WHERE k.id = sqlc.arg(id)
  AND k.tenant_id = sqlc.arg(tenant_id)
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS tm
      INNER JOIN users AS u ON u.id = tm.user_id
      WHERE tm.tenant_id = k.tenant_id
        AND tm.role IN ('owner', 'admin')
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  );
