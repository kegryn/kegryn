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
SELECT s.id, s.user_id, s.authentication_method, s.ip_address, s.user_agent,
       s.authenticated_at, s.last_seen_at, s.expires_at, s.created_at
FROM user_sessions AS s
JOIN users AS u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg(token_hash)
  AND s.revoked_at IS NULL
  AND s.expires_at > clock_timestamp()
  AND u.disabled_at IS NULL
  AND u.email_verified_at IS NOT NULL;

-- name: ListActiveUserSessions :many
SELECT id, user_id, authentication_method, ip_address, user_agent,
       authenticated_at, last_seen_at, expires_at, created_at
FROM user_sessions
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > now()
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at < sqlc.narg(date_to))
  AND (sqlc.narg(authentication_method)::text IS NULL OR authentication_method = sqlc.narg(authentication_method)::text)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'last_seen_at:asc' THEN last_seen_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'last_seen_at:desc' THEN last_seen_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:asc' THEN created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:desc' THEN created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'expires_at:asc' THEN expires_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'expires_at:desc' THEN expires_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'authenticated_at:asc' THEN authenticated_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'authenticated_at:desc' THEN authenticated_at END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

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
