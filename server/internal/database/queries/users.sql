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
