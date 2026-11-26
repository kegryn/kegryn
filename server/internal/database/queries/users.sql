-- name: UpsertUserByIdentity :one
WITH inserted AS (
    INSERT INTO users (
        identity_issuer,
        identity_subject
    )
    VALUES (
        sqlc.arg(identity_issuer),
        sqlc.arg(identity_subject)
    )
    ON CONFLICT ON CONSTRAINT uq_users_identity DO NOTHING
    RETURNING id, identity_issuer, identity_subject, created_at, updated_at
)
SELECT id, identity_issuer, identity_subject, created_at, updated_at
FROM inserted
UNION ALL
SELECT id, identity_issuer, identity_subject, created_at, updated_at
FROM users
WHERE identity_issuer = sqlc.arg(identity_issuer)
  AND identity_subject = sqlc.arg(identity_subject)
LIMIT 1;

-- name: GetUserByIdentity :one
SELECT id, identity_issuer, identity_subject, created_at, updated_at
FROM users
WHERE identity_issuer = sqlc.arg(identity_issuer)
  AND identity_subject = sqlc.arg(identity_subject)
LIMIT 1;
