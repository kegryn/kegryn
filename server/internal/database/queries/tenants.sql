-- name: CreateTenant :one
WITH owner_user AS (
    SELECT id
    FROM users
    WHERE identity_issuer = sqlc.arg(identity_issuer)
      AND identity_subject = sqlc.arg(identity_subject)
),
created_tenant AS (
    INSERT INTO tenants (name, email, status)
    SELECT sqlc.arg(name), sqlc.arg(email), 'active'
    FROM owner_user
    RETURNING *
),
added_owner AS (
    INSERT INTO tenant_members (tenant_id, user_id, role)
    SELECT created_tenant.id, owner_user.id, 'owner'
    FROM created_tenant
    CROSS JOIN owner_user
    RETURNING tenant_id
)
SELECT created_tenant.*
FROM created_tenant
INNER JOIN added_owner
    ON added_owner.tenant_id = created_tenant.id;

-- name: GetTenantByID :one
SELECT t.*
FROM tenants AS t
WHERE t.id = sqlc.arg(id)
  AND t.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS tm
      INNER JOIN users AS u ON u.id = tm.user_id
      WHERE tm.tenant_id = t.id
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
LIMIT 1;

-- name: UpdateTenant :one
UPDATE tenants AS t
SET
    name       = COALESCE(sqlc.narg(name), t.name),
    email      = COALESCE(sqlc.narg(email), t.email),
    updated_at = NOW()
WHERE t.id = sqlc.arg(id)
  AND t.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS tm
      INNER JOIN users AS u ON u.id = tm.user_id
      WHERE tm.tenant_id = t.id
        AND tm.role IN ('owner', 'admin')
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING t.*;

-- name: DeleteTenant :execrows
UPDATE tenants AS t
SET
    status     = 'disabled',
    updated_at = NOW()
WHERE t.id = sqlc.arg(id)
  AND t.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS tm
      INNER JOIN users AS u ON u.id = tm.user_id
      WHERE tm.tenant_id = t.id
        AND tm.role = 'owner'
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  );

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
