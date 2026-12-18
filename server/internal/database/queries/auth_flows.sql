-- name: CreateAuthFlow :one
INSERT INTO auth_flows (id, token_hash, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(token_hash), sqlc.arg(expires_at))
RETURNING *;

-- name: LockActiveAuthFlow :one
SELECT *
FROM auth_flows
WHERE token_hash = sqlc.arg(token_hash)
  AND change_session_id IS NULL
  AND state NOT IN ('completed', 'cancelled')
  AND expires_at > clock_timestamp()
FOR UPDATE;

-- name: IdentifyAuthFlow :one
UPDATE auth_flows
SET identifier = sqlc.arg(identifier),
    user_id = NULL,
    state = 'method',
    method = NULL,
    verified_at = NULL,
    version = version + 1
WHERE token_hash = sqlc.arg(token_hash)
  AND version = sqlc.arg(expected_version)
  AND state IN ('identify', 'method', 'password', 'email_verification', 'registration', 'recovery')
  AND expires_at > clock_timestamp()
RETURNING *;

-- name: SelectAuthFlowMethod :one
UPDATE auth_flows
SET method = sqlc.arg(method),
    state = CASE
        WHEN sqlc.arg(method)::text = 'password' THEN 'password'
        ELSE 'email_verification'
    END,
    user_id = NULL,
    verified_at = NULL,
    version = version + 1
WHERE token_hash = sqlc.arg(token_hash)
  AND version = sqlc.arg(expected_version)
  AND identifier IS NOT NULL
  AND state IN ('method', 'password', 'email_verification', 'registration', 'recovery')
  AND sqlc.arg(method)::text IN ('password', 'email_otp')
  AND expires_at > clock_timestamp()
RETURNING *;

-- name: MarkAuthFlowVerified :one
-- Call only in the transaction that validates the required authentication proof.
UPDATE auth_flows
SET user_id = sqlc.narg(user_id),
    verified_at = now(),
    state = sqlc.arg(next_state),
    version = version + 1
WHERE id = sqlc.arg(id)
  AND version = sqlc.arg(expected_version)
  AND state = sqlc.arg(expected_state)
  AND state IN ('password', 'email_verification', 'recovery')
  AND sqlc.arg(next_state)::text IN ('registration', 'recovery', 'password', 'email_verification')
  AND expires_at > clock_timestamp()
RETURNING *;

-- name: CompleteVerifiedAuthFlow :one
UPDATE auth_flows
SET state = 'completed',
    user_id = sqlc.arg(user_id),
    completed_at = now(),
    version = version + 1
WHERE id = sqlc.arg(id)
  AND version = sqlc.arg(expected_version)
  AND state NOT IN ('completed', 'cancelled')
  AND verified_at IS NOT NULL
  AND (user_id IS NULL OR user_id = sqlc.arg(user_id))
  AND expires_at > clock_timestamp()
RETURNING *;

-- name: CancelAuthFlow :one
UPDATE auth_flows
SET state = 'cancelled',
    identifier = NULL,
    user_id = NULL,
    method = NULL,
    verified_at = NULL,
    cancelled_at = now(),
    version = version + 1
WHERE token_hash = sqlc.arg(token_hash)
  AND version = sqlc.arg(expected_version)
  AND state NOT IN ('completed', 'cancelled')
  AND expires_at > clock_timestamp()
RETURNING *;

-- name: DeleteExpiredAuthFlows :execrows
DELETE FROM auth_flows
WHERE expires_at <= sqlc.arg(cutoff);

-- name: GetCurrentAuthFlow :one
SELECT f.state, f.version, f.identifier, f.method, f.expires_at,
       EXISTS (
           SELECT 1 FROM auth_challenges c
           WHERE c.flow_id = f.id AND c.flow_version = f.version
             AND c.purpose = 'password_recovery'
             AND c.revoked_at IS NULL AND c.consumed_at IS NULL
       ) AS recovery
FROM auth_flows f
WHERE f.token_hash = sqlc.arg(token_hash)
  AND f.change_session_id IS NULL
  AND f.state NOT IN ('completed', 'cancelled')
  AND f.expires_at > clock_timestamp();

-- name: AuthFlowExpired :one
SELECT (expires_at <= clock_timestamp())::boolean AS expired
FROM auth_flows
WHERE token_hash = sqlc.arg(token_hash);

-- name: CreateEmailChange :one
INSERT INTO auth_flows (token_hash, user_id, change_session_id, identifier, state, method, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(user_id), sqlc.arg(change_session_id), sqlc.arg(identifier),
        'email_verification', 'email_otp', now() + interval '10 minutes')
RETURNING *;

-- name: LockEmailChange :one
SELECT * FROM auth_flows
WHERE user_id = sqlc.arg(user_id) AND change_session_id = sqlc.arg(change_session_id)
  AND state = 'email_verification' AND expires_at > clock_timestamp()
FOR UPDATE;

-- name: CancelEmailChanges :exec
DELETE FROM auth_flows WHERE user_id = sqlc.arg(user_id) AND change_session_id IS NOT NULL;

-- name: AdvanceEmailChange :one
UPDATE auth_flows SET version = version + 1
WHERE id = sqlc.arg(id) AND change_session_id IS NOT NULL AND expires_at > clock_timestamp()
RETURNING *;
