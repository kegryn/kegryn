-- name: ResolveBFFIdentityUser :one
-- Only a verified email from the signed Console assertion can provision or
-- refresh a Go user. A conflicting email fails through the unique constraint.
INSERT INTO users (identity_issuer, identity_subject, email, email_verified, name)
VALUES (
    sqlc.arg(identity_issuer),
    sqlc.arg(identity_subject),
    sqlc.arg(email),
    TRUE,
    sqlc.narg(name)
)
ON CONFLICT (identity_issuer, identity_subject) DO UPDATE
SET
    email = EXCLUDED.email,
    email_verified = TRUE,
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

-- name: GetUserByEmail :one
SELECT *
FROM users
WHERE email = sqlc.arg(email)
  AND disabled_at IS NULL
LIMIT 1;

-- name: GetUserByEmailIncludingDisabled :one
SELECT *
FROM users
WHERE email = sqlc.arg(email)
LIMIT 1;

-- name: DisableUser :exec
UPDATE users
SET
    disabled_at = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND disabled_at IS NULL;
