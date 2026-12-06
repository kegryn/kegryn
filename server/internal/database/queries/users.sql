-- name: UpsertIdentityUser :one
-- Signed suspension/deletion events are durable local tombstones, including
-- when Kinde delivers a webhook before the user's first Leamout sign-in.
INSERT INTO users (identity_issuer, identity_subject, name, email, email_verified)
SELECT sqlc.arg(identity_issuer), sqlc.arg(identity_subject), sqlc.narg(name), sqlc.arg(email), TRUE
WHERE NOT EXISTS (
    SELECT 1
    FROM kinde_identity_events AS e
    WHERE e.issuer = sqlc.arg(identity_issuer)
      AND e.subject = sqlc.arg(identity_subject)
      AND e.disable_user = TRUE
)
ON CONFLICT (identity_issuer, identity_subject) DO UPDATE
SET name = EXCLUDED.name, email = EXCLUDED.email, email_verified = TRUE, updated_at = NOW()
WHERE users.disabled_at IS NULL
RETURNING *;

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
