-- name: CreateEmailDelivery :exec
INSERT INTO email_deliveries (
    id,
    recipient,
    template,
    encrypted_data,
    cancellation_key,
    expires_at
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(recipient),
    sqlc.arg(template),
    sqlc.arg(encrypted_data),
    sqlc.narg(cancellation_key),
    sqlc.arg(expires_at)
);

-- name: ExpireEmailDeliveries :exec
UPDATE email_deliveries
SET
    status = 'expired',
    encrypted_data = NULL,
    locked_at = NULL,
    lock_token = NULL
WHERE
    status IN ('pending', 'sending')
    AND expires_at <= now();

-- name: FailExhaustedEmailDeliveries :exec
UPDATE email_deliveries
SET
    status = 'failed',
    encrypted_data = NULL,
    lock_token = NULL,
    locked_at = NULL,
    last_error_code = 'attempts_exhausted'
WHERE
    attempts >= 5
    AND (
        status = 'pending'
        OR (
            status = 'sending'
            AND locked_at < now() - interval '60 seconds'
        )
    );

-- name: ClaimEmailDelivery :one
WITH candidate AS (
    SELECT id
    FROM email_deliveries
    WHERE
        expires_at > now()
        AND attempts < 5
        AND (
            (status = 'pending' AND available_at <= now())
            OR (
                status = 'sending'
                AND locked_at < now() - interval '60 seconds'
            )
        )
    ORDER BY available_at
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
UPDATE email_deliveries d
SET
    status = 'sending',
    attempts = d.attempts + 1,
    locked_at = now(),
    lock_token = sqlc.arg(lock_token)
FROM candidate
WHERE d.id = candidate.id
RETURNING d.*;

-- name: CompleteEmailDelivery :execrows
UPDATE email_deliveries
SET
    status = 'sent',
    last_error_code = NULL,
    encrypted_data = NULL,
    provider_message_id = sqlc.arg(provider_message_id),
    sent_at = now(),
    locked_at = NULL,
    lock_token = NULL
WHERE
    id = sqlc.arg(id)
    AND lock_token = sqlc.arg(lock_token)
    AND status = 'sending';

-- name: FailEmailDelivery :exec
UPDATE email_deliveries
SET
    status = CASE
        WHEN expires_at <= statement_timestamp() THEN 'expired'
        WHEN sqlc.arg(terminal)::boolean THEN 'failed'
        ELSE 'pending'
    END,
    encrypted_data = CASE
        WHEN expires_at <= statement_timestamp() OR sqlc.arg(terminal)::boolean THEN NULL
        ELSE encrypted_data
    END,
    last_error_code = sqlc.arg(error_code),
    available_at = now() + sqlc.arg(delay_seconds)::integer * interval '1 second',
    locked_at = NULL,
    lock_token = NULL
WHERE
    id = sqlc.arg(id)
    AND lock_token = sqlc.arg(lock_token)
    AND status = 'sending';

-- name: IsEmailDeliveryReady :one
SELECT EXISTS (
    SELECT 1
    FROM email_deliveries
    WHERE
        id = sqlc.arg(id)
        AND lock_token = sqlc.arg(lock_token)
        AND status = 'sending'
        AND locked_at > clock_timestamp() - interval '30 seconds'
        AND expires_at > clock_timestamp()
);

-- name: CancelEmailDeliveries :exec
UPDATE email_deliveries
SET
    status = 'cancelled',
    encrypted_data = NULL,
    locked_at = NULL,
    lock_token = NULL
WHERE
    cancellation_key = sqlc.arg(cancellation_key)
    AND status IN ('pending', 'sending');

-- name: HasRecentEmailDelivery :one
SELECT EXISTS (
    SELECT 1
    FROM email_deliveries
    WHERE cancellation_key = sqlc.arg(cancellation_key)
      AND template = sqlc.arg(template)
      AND status IN ('pending', 'sending', 'sent')
      AND created_at > sqlc.arg(since)::timestamptz
);

-- name: ListEmailRecipients :many
SELECT COALESCE(u.email, o.email)::citext AS email,
       COALESCE(NULLIF(trim(regexp_replace(o.name, '[[:space:]]+', ' ', 'g')), ''), 'Your organization')::text AS organization
FROM organizations o
LEFT JOIN organization_members m ON m.organization_id = o.id
    AND m.user_id = sqlc.narg(user_id)::uuid AND m.status = 'active'
LEFT JOIN users u ON u.id = m.user_id AND u.disabled_at IS NULL AND u.email_verified_at IS NOT NULL
WHERE o.id = sqlc.arg(organization_id)
  AND o.status = 'active' AND o.deleted_at IS NULL
  AND (sqlc.narg(user_id)::uuid IS NULL OR u.id IS NOT NULL);
