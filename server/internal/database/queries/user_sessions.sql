-- name: CreateUserSession :one
INSERT INTO user_sessions (
    user_id, token_hash, authentication_method, ip_address, user_agent, expires_at
)
SELECT
    u.id, sqlc.arg(token_hash), sqlc.arg(authentication_method),
    sqlc.narg(ip_address), sqlc.narg(user_agent), sqlc.arg(expires_at)
FROM users AS u
WHERE u.id = sqlc.arg(user_id)
  AND u.disabled_at IS NULL
  AND u.email_verified_at IS NOT NULL
RETURNING *;

-- name: ResolveUserSession :one
SELECT s.*
FROM user_sessions AS s
JOIN users AS u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg(token_hash)
  AND s.revoked_at IS NULL
  AND s.expires_at > now()
  AND u.disabled_at IS NULL
  AND u.email_verified_at IS NOT NULL;

-- name: ListActiveUserSessions :many
SELECT id, user_id, authentication_method, ip_address, user_agent,
       authenticated_at, last_seen_at, expires_at, created_at
FROM user_sessions
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > now()
ORDER BY last_seen_at DESC, id;

-- name: TouchUserSession :execrows
UPDATE user_sessions
SET last_seen_at = now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > now()
  AND last_seen_at < sqlc.arg(touch_before);

-- name: RevokeUserSession :execrows
UPDATE user_sessions
SET revoked_at = now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: RevokeAllUserSessions :execrows
UPDATE user_sessions
SET revoked_at = now()
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: DeleteExpiredUserSessions :execrows
DELETE FROM user_sessions
WHERE expires_at <= sqlc.arg(cutoff);

-- name: GetCurrentSession :one
SELECT id, user_id, authentication_method, ip_address, user_agent,
       authenticated_at, last_seen_at, expires_at, created_at
FROM user_sessions
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > clock_timestamp();
