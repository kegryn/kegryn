-- name: CreateTenant :one
WITH created_tenant AS (
    INSERT INTO tenants (
        name,
        email,
        status,
        customer_id
    )
    VALUES (
        sqlc.arg(name),
        sqlc.arg(email),
        COALESCE(sqlc.narg(status), 'active'),
        sqlc.narg(customer_id)
    )
    RETURNING *
),
added_owner AS (
    INSERT INTO tenant_members (
        tenant_id,
        user_id,
        role
    )
    SELECT
        id,
        sqlc.arg(user_id),
        'owner'
    FROM created_tenant
    RETURNING tenant_id
)
SELECT t.*
FROM created_tenant AS t
INNER JOIN added_owner AS o
    ON o.tenant_id = t.id;

-- name: GetTenantByID :one
SELECT *
FROM tenants
WHERE id = sqlc.arg(id)
  AND status = 'active'
LIMIT 1;

-- name: UpdateTenant :one
UPDATE tenants
SET
    name        = COALESCE(sqlc.narg(name), name),
    email       = COALESCE(sqlc.narg(email), email),
    customer_id = COALESCE(sqlc.narg(customer_id), customer_id),
    updated_at  = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: DeleteTenant :exec
UPDATE tenants
SET
    status     = 'disabled',
    updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: ListTenantsByUser :many
SELECT t.*
FROM tenants AS t
INNER JOIN tenant_members AS tm
    ON tm.tenant_id = t.id
INNER JOIN users AS u
    ON u.id = tm.user_id
WHERE u.identity_issuer = sqlc.arg(identity_issuer)
  AND u.identity_subject = sqlc.arg(identity_subject)
  AND t.status = 'active'
ORDER BY t.created_at DESC;
