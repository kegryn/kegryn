-- name: UpsertUserByIdentity :one
INSERT INTO users (
    identity_issuer,
    identity_subject,
    email,
    email_verified,
    full_name,
    avatar_url,
    last_login_at
)
VALUES (
    sqlc.arg(identity_issuer),
    sqlc.arg(identity_subject),
    sqlc.arg(email),
    COALESCE(sqlc.arg(email_verified), FALSE),
    sqlc.narg(full_name),
    sqlc.narg(avatar_url),
    now()
)
ON CONFLICT ON CONSTRAINT uq_users_identity
DO UPDATE SET
    email          = EXCLUDED.email,
    email_verified = users.email_verified OR EXCLUDED.email_verified,
    full_name      = COALESCE(EXCLUDED.full_name, users.full_name),
    avatar_url     = COALESCE(EXCLUDED.avatar_url, users.avatar_url),
    last_login_at  = now()
RETURNING *;

-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetUserByIdentity :one
SELECT *
FROM users
WHERE identity_issuer = sqlc.arg(identity_issuer)
  AND identity_subject = sqlc.arg(identity_subject)
LIMIT 1;

-- name: GetUserByEmail :one
SELECT *
FROM users
WHERE email = sqlc.arg(email)
LIMIT 1;

-- name: UpdateUserProfile :one
UPDATE users
SET
    full_name  = COALESCE(sqlc.narg(full_name), full_name),
    avatar_url = COALESCE(sqlc.narg(avatar_url), avatar_url)
WHERE id = sqlc.arg(id)
RETURNING *;