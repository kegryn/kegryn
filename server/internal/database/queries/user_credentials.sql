-- name: CreateUserCredential :one
INSERT INTO user_credentials (user_id, password_hash, password_changed_at)
VALUES (sqlc.arg(user_id), sqlc.arg(password_hash), clock_timestamp())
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
    password_changed_at = clock_timestamp()
WHERE user_id = sqlc.arg(user_id)
  AND password_hash = sqlc.arg(expected_password_hash)
RETURNING *;

-- name: PasswordChangedSince :one
-- Called under the user lock, before replacing a recovered password.
SELECT EXISTS (
    SELECT 1 FROM user_credentials
    WHERE user_id = sqlc.arg(user_id)
      AND password_changed_at >= sqlc.arg(flow_started_at)::timestamptz
) AS changed;
