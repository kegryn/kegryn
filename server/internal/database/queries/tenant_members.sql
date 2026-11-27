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
    role = EXCLUDED.role,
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
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS actor
      INNER JOIN users AS u
          ON u.id = actor.user_id
      WHERE actor.tenant_id = tm.tenant_id
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
LIMIT 1;

-- name: ListTenantMembers :many
SELECT tm.*
FROM tenant_members AS tm
INNER JOIN tenants AS t
    ON t.id = tm.tenant_id
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND t.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS actor
      INNER JOIN users AS u
          ON u.id = actor.user_id
      WHERE actor.tenant_id = tm.tenant_id
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY
    CASE tm.role
        WHEN 'owner' THEN 1
        WHEN 'admin' THEN 2
        ELSE 3
    END,
    tm.created_at ASC;

-- name: UpdateTenantMember :one
UPDATE tenant_members AS tm
SET
    role = sqlc.arg(role),
    updated_at = NOW()
FROM tenants AS t
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.user_id = sqlc.arg(user_id)
  AND t.id = tm.tenant_id
  AND t.status = 'active'
  AND tm.role <> 'owner'
  AND sqlc.arg(role)::text IN ('admin', 'member')
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS actor
      INNER JOIN users AS u
          ON u.id = actor.user_id
      WHERE actor.tenant_id = tm.tenant_id
        AND actor.role = 'owner'
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING tm.*;

-- name: DeleteTenantMember :execrows
DELETE FROM tenant_members AS tm
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.user_id = sqlc.arg(user_id)
  AND tm.role <> 'owner'
  AND EXISTS (
      SELECT 1
      FROM tenants AS t
      WHERE t.id = tm.tenant_id
        AND t.status = 'active'
  )
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS actor
      INNER JOIN users AS u
          ON u.id = actor.user_id
      WHERE actor.tenant_id = tm.tenant_id
        AND (
            actor.role = 'owner'
            OR (actor.role = 'admin' AND tm.role = 'member')
        )
        AND u.identity_issuer = sqlc.arg(identity_issuer)
        AND u.identity_subject = sqlc.arg(identity_subject)
  );
