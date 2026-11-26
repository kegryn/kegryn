-- name: CreateTenant :one
WITH created_tenant AS (
    INSERT INTO tenants (
        name,
        slug,
        email,
        status,
        customer_id
    )
    VALUES (
        sqlc.arg(name),
        sqlc.arg(slug),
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

-- name: GetTenantBySlug :one
SELECT *
FROM tenants
WHERE slug = sqlc.arg(slug)
  AND status = 'active'
LIMIT 1;

-- name: UpdateTenant :one
UPDATE tenants
SET
    name        = COALESCE(sqlc.narg(name), name),
    slug        = COALESCE(sqlc.narg(slug), slug),
    email       = COALESCE(sqlc.narg(email), email),
    customer_id = COALESCE(sqlc.narg(customer_id), customer_id)
WHERE id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: DeleteTenant :exec
UPDATE tenants
SET
    status     = 'disabled',
    updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: ListTenantMembers :many
SELECT *
FROM tenant_members AS tm
INNER JOIN tenants AS t
    ON t.id = tm.tenant_id
INNER JOIN users AS u
    ON u.id = tm.user_id
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND t.status = 'active'
ORDER BY
    CASE tm.role
        WHEN 'owner' THEN 1
        WHEN 'admin' THEN 2
        ELSE 3
    END,
    tm.created_at ASC;
