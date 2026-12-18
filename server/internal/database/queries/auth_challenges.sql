-- name: CreateAuthChallenge :one
-- The caller must hold the corresponding auth flow lock.
INSERT INTO auth_challenges (
    id, flow_id, flow_version, purpose, code_digest, key_id, max_attempts, expires_at
)
SELECT
    sqlc.arg(id), f.id, f.version, sqlc.arg(purpose), sqlc.arg(code_digest),
    sqlc.arg(key_id), sqlc.arg(max_attempts), sqlc.arg(expires_at)
FROM auth_flows AS f
WHERE f.id = sqlc.arg(flow_id)
  AND f.version = sqlc.arg(flow_version)
  AND f.state IN ('email_verification', 'registration', 'recovery')
  AND f.expires_at > clock_timestamp()
  AND sqlc.arg(expires_at)::timestamptz <= f.expires_at
RETURNING *;

-- name: LockActiveAuthChallenge :one
SELECT *
FROM auth_challenges
WHERE flow_id = sqlc.arg(flow_id)
  AND flow_version = sqlc.arg(flow_version)
  AND consumed_at IS NULL
  AND revoked_at IS NULL
  AND delivery_status = 'accepted'
  AND attempts < max_attempts
  AND expires_at > clock_timestamp()
FOR UPDATE;

-- name: RecordAuthChallengeAttempt :one
-- The caller must lock the flow before the challenge and verify the keyed digest.
-- Commit failed attempts; commit successful consumption with its domain mutation.
UPDATE auth_challenges AS c
SET attempts = c.attempts + 1,
    version = c.version + 1,
    consumed_at = CASE WHEN sqlc.arg(verified)::boolean THEN now() ELSE NULL END
FROM auth_flows AS f
WHERE c.id = sqlc.arg(id)
  AND c.version = sqlc.arg(expected_version)
  AND c.flow_id = f.id
  AND c.flow_version = f.version
  AND f.state NOT IN ('completed', 'cancelled')
  AND f.expires_at > clock_timestamp()
  AND c.consumed_at IS NULL
  AND c.revoked_at IS NULL
  AND c.delivery_status = 'accepted'
  AND c.attempts < c.max_attempts
  AND c.expires_at > clock_timestamp()
RETURNING c.*;

-- name: RevokeAuthFlowChallenges :execrows
UPDATE auth_challenges
SET revoked_at = now(),
    version = version + 1
WHERE flow_id = sqlc.arg(flow_id)
  AND consumed_at IS NULL
  AND revoked_at IS NULL;

-- name: DeleteExpiredAuthChallenges :execrows
DELETE FROM auth_challenges
WHERE expires_at <= sqlc.arg(cutoff)
  AND (consumed_at IS NOT NULL OR revoked_at IS NOT NULL);

-- name: RecentlySent :one
SELECT EXISTS (
    SELECT 1 FROM auth_challenges
    WHERE flow_id = sqlc.arg(flow_id)
      AND delivery_status <> 'failed'
      AND created_at > clock_timestamp() - interval '45 seconds'
) AS recent;

-- name: GetResendPurpose :one
SELECT purpose
FROM auth_challenges
WHERE flow_id = sqlc.arg(flow_id)
  AND flow_version = sqlc.arg(flow_version)
  AND consumed_at IS NULL
  AND revoked_at IS NULL;

-- name: RecordChallengeDelivery :execrows
-- Preserve the purpose for resend, but never accept an unconfirmed code.
UPDATE auth_challenges AS c
SET delivery_status = CASE WHEN sqlc.arg(accepted)::boolean THEN 'accepted' ELSE 'failed' END,
    version = c.version + 1
FROM auth_flows AS f
WHERE f.token_hash = sqlc.arg(token_hash)
  AND f.version = sqlc.arg(flow_version)
  AND c.flow_id = f.id
  AND c.flow_version = f.version
  AND c.consumed_at IS NULL
  AND c.revoked_at IS NULL
  AND c.delivery_status = 'pending'
  AND c.expires_at > clock_timestamp()
  AND f.expires_at > clock_timestamp();
