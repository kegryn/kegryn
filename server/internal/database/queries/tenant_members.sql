-- name: CreateTenantMember :one
INSERT INTO tenant_members (
    tenant_id,
    user_id,
    role
)
VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(user_id),
    COALESCE(sqlc.narg(role), 'member')
)
ON CONFLICT (tenant_id, user_id)
DO UPDATE SET
    role       = EXCLUDED.role,
    updated_at = NOW()
RETURNING *;

-- name: GetTenantMember :one
SELECT tm.*
FROM tenant_members AS tm
INNER JOIN tenants AS t
    ON t.id = tm.tenant_id
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.user_id = sqlc.arg(user_id)
  AND t.status = 'active'
LIMIT 1;

-- name: UpdateTenantMember :one
UPDATE tenant_members AS tm
SET
    role       = COALESCE(sqlc.narg(role), tm.role),
    updated_at = NOW()
FROM tenants AS t
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.user_id = sqlc.arg(user_id)
  AND t.id = tm.tenant_id
  AND t.status = 'active'
RETURNING tm.*;

-- name: DeleteTenantMember :exec
DELETE FROM tenant_members
WHERE tenant_id = sqlc.arg(tenant_id)
  AND user_id = sqlc.arg(user_id);
 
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
