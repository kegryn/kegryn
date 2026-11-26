-- name: UpsertUserByIdentity :one
INSERT INTO users (
    identity_issuer,
    identity_subject,
    email
)
VALUES (
    sqlc.arg(identity_issuer),
    sqlc.arg(identity_subject),
    sqlc.arg(email)
)
ON CONFLICT ON CONSTRAINT uq_users_identity
DO UPDATE SET
    email = EXCLUDED.email
RETURNING id, identity_issuer, identity_subject, email, created_at, updated_at;

-- name: GetUserByIdentity :one
SELECT id, identity_issuer, identity_subject, email, created_at, updated_at
FROM users
WHERE identity_issuer = sqlc.arg(identity_issuer)
  AND identity_subject = sqlc.arg(identity_subject)
LIMIT 1;
