-- name: CreateOrganizationWithOwner :one
WITH new_organization AS (
    INSERT INTO organizations (name, email)
    SELECT sqlc.arg(name), COALESCE(sqlc.narg(email)::citext, u.email)
    FROM users AS u
    WHERE u.id = sqlc.arg(user_id)
      AND u.disabled_at IS NULL
      AND u.email_verified_at IS NOT NULL
    FOR UPDATE OF u
    RETURNING *
), owner_membership AS (
    INSERT INTO organization_members (
        organization_id,
        user_id,
        role
    )
    SELECT
        o.id,
        sqlc.arg(user_id),
        'owner'
    FROM new_organization AS o
    RETURNING organization_id
)
SELECT o.*
FROM new_organization AS o
JOIN owner_membership AS om
  ON om.organization_id = o.id;

-- name: GetOrganizationByID :one
SELECT *
FROM organizations
WHERE id = sqlc.arg(id)
  AND status = 'active'
  AND deleted_at IS NULL
LIMIT 1;

-- name: UpdateOrganization :one
UPDATE organizations
SET
    email = COALESCE(sqlc.narg(email)::citext, email),
    name = COALESCE(sqlc.narg(name), name),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'active'
  AND deleted_at IS NULL
RETURNING *;

-- name: DeleteOrganization :exec
UPDATE organizations
SET
    status = 'disabled',
    deleted_at = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL;

-- name: GetOrganizationForMember :one
SELECT sqlc.embed(o), m.role AS member_role
FROM organizations AS o
JOIN organization_members AS m ON m.organization_id = o.id
JOIN users AS u ON u.id = m.user_id
WHERE o.id = sqlc.arg(organization_id)
  AND m.user_id = sqlc.arg(user_id)
  AND m.status = 'active'
  AND o.status = 'active'
  AND o.deleted_at IS NULL
  AND u.disabled_at IS NULL;

-- name: ListOrganizationsByUserID :many
SELECT sqlc.embed(o), m.role AS member_role
FROM organizations AS o
JOIN organization_members AS m ON m.organization_id = o.id
JOIN users AS u ON u.id = m.user_id
WHERE m.user_id = sqlc.arg(user_id)
  AND m.status = 'active'
  AND o.status = 'active'
  AND o.deleted_at IS NULL
  AND u.disabled_at IS NULL
ORDER BY o.created_at DESC;

-- Serialize organization capacity checks with the following write. Count in
-- a separate statement so a waiting READ COMMITTED transaction sees the winner.
-- name: LockBillingCapacity :one
SELECT id
FROM organizations
WHERE id = sqlc.arg(organization_id)
FOR NO KEY UPDATE;

-- name: LockOrganization :one
SELECT *
FROM organizations
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL
FOR UPDATE;

-- name: LockTransferUsers :many
SELECT id, email, name
FROM users
WHERE id IN (sqlc.arg(actor_id), sqlc.arg(recipient_id))
  AND disabled_at IS NULL
  AND email_verified_at IS NOT NULL
ORDER BY id
FOR UPDATE;

-- name: SetOwnershipRole :execrows
UPDATE organization_members
SET role = sqlc.arg(new_role)
WHERE organization_id = sqlc.arg(organization_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active'
  AND role = sqlc.arg(expected_role);

-- name: AuditOrganizationChange :exec
INSERT INTO audit_events (
    organization_id,
    actor_type,
    actor_id,
    action,
    target_type,
    target_id
)
VALUES (
    sqlc.arg(organization_id),
    'user',
    sqlc.arg(actor_id),
    sqlc.arg(action),
    sqlc.arg(target_type),
    sqlc.arg(target_id)
);
