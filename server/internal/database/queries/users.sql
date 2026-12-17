-- name: ResolveBFFIdentityUser :one
-- Resolve the external identity using the immutable issuer and subject.
-- Email remains profile metadata and uniqueness conflicts fail closed.
INSERT INTO users (identity_issuer, identity_subject, email, name)
VALUES (
    sqlc.arg(identity_issuer),
    sqlc.arg(identity_subject),
    sqlc.arg(email),
    sqlc.narg(name)
)
ON CONFLICT (identity_issuer, identity_subject) DO UPDATE
SET
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    updated_at = NOW()
WHERE users.disabled_at IS NULL
RETURNING *;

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
