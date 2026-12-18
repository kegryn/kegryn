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

-- name: OwnsOrganization :one
SELECT EXISTS (
    SELECT 1 FROM organization_members m JOIN organizations o ON o.id = m.organization_id
    WHERE m.user_id = sqlc.arg(user_id) AND m.role = 'owner' AND o.deleted_at IS NULL
);

-- name: DeleteUserMemberships :exec
DELETE FROM organization_members WHERE user_id = sqlc.arg(user_id);

-- name: DeletePasswordCredential :exec
DELETE FROM user_credentials WHERE user_id = sqlc.arg(user_id);

-- name: RetireUser :exec
UPDATE users
SET email = gen_random_uuid()::text || '@deleted.invalid', name = NULL, email_verified_at = NULL,
    disabled_at = now(), deleted_at = now(), auth_valid_after = clock_timestamp()
WHERE id = sqlc.arg(id);

-- name: SetUserDisabled :one
UPDATE users
SET disabled_at = CASE WHEN sqlc.arg(disabled)::boolean THEN now() ELSE NULL END,
    auth_valid_after = clock_timestamp()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
  AND (disabled_at IS NULL) = sqlc.arg(disabled)::boolean
RETURNING *;

-- name: ReplaceUserEmail :exec
UPDATE users SET email = sqlc.arg(email), email_verified_at = now(), auth_valid_after = clock_timestamp()
WHERE id = sqlc.arg(id) AND disabled_at IS NULL;

-- name: AuditAccountChange :exec
INSERT INTO audit_events (actor_type, actor_id, action, target_type, target_id)
VALUES (sqlc.arg(actor_type), sqlc.narg(actor_id), sqlc.arg(action), 'user', sqlc.arg(target_id));
