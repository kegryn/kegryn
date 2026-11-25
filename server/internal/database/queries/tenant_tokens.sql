-- name: CreateTenantToken :one
INSERT INTO tenant_tokens (
    tenant_id,
    created_by,
    name,
    token_prefix,
    token_hash,
    expires_at
)
VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(created_by),
    sqlc.arg(name),
    sqlc.arg(token_prefix),
    sqlc.arg(token_hash),
    sqlc.narg(expires_at)
)
RETURNING *;

-- name: GetTenantTokenByID :one
SELECT tt.*
FROM tenant_tokens AS tt
INNER JOIN tenants AS t
    ON t.id = tt.tenant_id
WHERE tt.id = sqlc.arg(id)
  AND tt.tenant_id = sqlc.arg(tenant_id)
  AND t.status = 'active'
LIMIT 1;

-- name: GetActiveTenantTokenByHash :one
SELECT tt.*
FROM tenant_tokens AS tt
INNER JOIN tenants AS t
    ON t.id = tt.tenant_id
WHERE tt.token_hash = sqlc.arg(token_hash)
  AND t.status = 'active'
  AND (tt.expires_at IS NULL OR tt.expires_at > NOW())
LIMIT 1;

-- name: ListTenantTokens :many
SELECT tt.*
FROM tenant_tokens AS tt
INNER JOIN tenants AS t
    ON t.id = tt.tenant_id
WHERE tt.tenant_id = sqlc.arg(tenant_id)
  AND t.status = 'active'
ORDER BY tt.created_at DESC;

-- name: UpdateTenantToken :one
UPDATE tenant_tokens AS tt
SET
    name       = COALESCE(sqlc.narg(name), tt.name),
    expires_at = COALESCE(sqlc.narg(expires_at), tt.expires_at),
    updated_at = NOW()
FROM tenants AS t
WHERE tt.id = sqlc.arg(id)
  AND tt.tenant_id = sqlc.arg(tenant_id)
  AND t.id = tt.tenant_id
  AND t.status = 'active'
RETURNING tt.*;

-- name: TouchTenantTokenLastUsed :exec
UPDATE tenant_tokens
SET
    last_used_at = NOW(),
    updated_at   = NOW()
WHERE id = sqlc.arg(id);

-- name: DeleteTenantToken :exec
DELETE FROM tenant_tokens
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id);