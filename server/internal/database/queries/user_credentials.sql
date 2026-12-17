-- name: CreateUserCredential :one
INSERT INTO user_credentials (user_id, password_hash)
VALUES (sqlc.arg(user_id), sqlc.arg(password_hash))
RETURNING *;

-- name: GetUserCredential :one
SELECT *
FROM user_credentials
WHERE user_id = sqlc.arg(user_id);

-- name: LockUserCredential :one
SELECT *
FROM user_credentials
WHERE user_id = sqlc.arg(user_id)
FOR UPDATE;

-- name: ReplaceUserCredential :one
UPDATE user_credentials
SET password_hash = sqlc.arg(password_hash),
    password_changed_at = now()
WHERE user_id = sqlc.arg(user_id)
  AND password_hash = sqlc.arg(expected_password_hash)
RETURNING *;
