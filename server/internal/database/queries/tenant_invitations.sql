-- name: CreateTenantInvitation :one
INSERT INTO tenant_invitations (
    tenant_id,
    invited_by,
    email,
    role,
    token_hash,
    expires_at
)
VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(invited_by),
    sqlc.arg(email),
    COALESCE(sqlc.narg(role), 'member'),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: GetTenantInvitationByID :one
SELECT *
FROM tenant_invitations
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetTenantInvitationByTokenHash :one
SELECT *
FROM tenant_invitations
WHERE token_hash = sqlc.arg(token_hash)
LIMIT 1;

-- name: AcceptTenantInvitation :one
UPDATE tenant_invitations
SET
    status      = 'accepted',
    accepted_at = NOW(),
    updated_at  = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'pending'
  AND expires_at > NOW()
RETURNING *;

-- name: RevokeTenantInvitation :one
UPDATE tenant_invitations
SET
    status     = 'revoked',
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
  AND status = 'pending'
RETURNING *;

-- name: ExpireTenantInvitation :one
UPDATE tenant_invitations
SET
    status     = 'expired',
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'pending'
  AND expires_at <= NOW()
RETURNING *;