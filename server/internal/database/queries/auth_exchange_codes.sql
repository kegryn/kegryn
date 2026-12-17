-- name: CreateAuthExchangeCode :one
INSERT INTO auth_exchange_codes (
    flow_id, user_id, code_hash, code_challenge, redirect_uri, expires_at
)
SELECT
    f.id, f.user_id, sqlc.arg(code_hash), sqlc.arg(code_challenge),
    sqlc.arg(redirect_uri), sqlc.arg(expires_at)
FROM auth_flows AS f
JOIN users AS u ON u.id = f.user_id
WHERE f.id = sqlc.arg(flow_id)
  AND f.state = 'completed'
  AND f.verified_at IS NOT NULL
  AND f.expires_at > clock_timestamp()
  AND u.disabled_at IS NULL
  AND u.email_verified_at IS NOT NULL
  AND sqlc.arg(expires_at)::timestamptz <= f.expires_at
RETURNING *;

-- name: ConsumeAuthExchangeCode :one
-- The caller computes the S256 proof from the browser's verifier and must
-- create the session in the same transaction as this consumption.
UPDATE auth_exchange_codes AS c
SET consumed_at = now()
FROM users AS u, auth_flows AS f
WHERE c.code_hash = sqlc.arg(code_hash)
  AND c.code_challenge = sqlc.arg(code_challenge)
  AND c.redirect_uri = sqlc.arg(redirect_uri)
  AND c.consumed_at IS NULL
  AND c.expires_at > clock_timestamp()
  AND u.id = c.user_id
  AND u.disabled_at IS NULL
  AND u.email_verified_at IS NOT NULL
  AND f.id = c.flow_id
  AND f.user_id = c.user_id
  AND f.state = 'completed'
  AND f.expires_at > clock_timestamp()
RETURNING c.*;

-- name: DeleteExpiredAuthExchangeCodes :execrows
DELETE FROM auth_exchange_codes
WHERE expires_at <= sqlc.arg(cutoff);

-- name: ExchangeOwner :one
SELECT c.user_id, f.method FROM auth_exchange_codes c JOIN auth_flows f ON f.id = c.flow_id
WHERE c.code_hash = sqlc.arg(code_hash) AND c.consumed_at IS NULL;

-- name: RevokePendingExchanges :exec
UPDATE auth_exchange_codes SET consumed_at = now()
WHERE user_id = sqlc.arg(user_id) AND consumed_at IS NULL;
