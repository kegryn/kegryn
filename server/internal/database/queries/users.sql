-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = sqlc.arg(id)
  AND disabled_at IS NULL
LIMIT 1;

-- name: CreateVerifiedIdentityUser :one
INSERT INTO users (email, name, email_verified_at)
VALUES (sqlc.arg(email), sqlc.narg(name), now())
RETURNING *;

-- name: GetActiveIdentityUserByEmail :one
SELECT *
FROM users
WHERE email = sqlc.arg(email)
  AND disabled_at IS NULL
LIMIT 1;

-- name: LockActiveIdentityUser :one
SELECT *
FROM users
WHERE id = sqlc.arg(id)
  AND disabled_at IS NULL
FOR UPDATE;

-- name: MarkIdentityUserEmailVerified :one
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, now())
WHERE id = sqlc.arg(id)
  AND email = sqlc.arg(email)
  AND disabled_at IS NULL
RETURNING *;

-- name: UpdateIdentityUserName :one
UPDATE users
SET name = sqlc.narg(name)
WHERE id = sqlc.arg(id)
  AND disabled_at IS NULL
RETURNING *;

-- name: AuditIdentity :exec
INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id)
SELECT organization_id, 'user', user_id, sqlc.arg(action)::text, 'user', user_id
FROM organization_members WHERE user_id = sqlc.arg(user_id) AND status = 'active';
