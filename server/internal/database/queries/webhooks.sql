-- name: CreateWebhookEndpoint :one
INSERT INTO webhook_endpoints (
    tenant_id,
    name,
    url,
    secret_ciphertext,
    secret_key_version,
    subscribed_events
)
SELECT
    sqlc.arg(tenant_id),
    sqlc.arg(name),
    sqlc.arg(url),
    sqlc.arg(secret_ciphertext),
    sqlc.arg(secret_key_version),
    sqlc.arg(subscribed_events)
WHERE EXISTS (
    SELECT 1
    FROM tenant_members AS member
    INNER JOIN users AS actor
        ON actor.id = member.user_id
    INNER JOIN tenants AS tenant
        ON tenant.id = member.tenant_id
    WHERE member.tenant_id = sqlc.arg(tenant_id)
      AND member.role IN ('owner', 'admin')
      AND tenant.status = 'active'
      AND actor.identity_issuer = sqlc.arg(identity_issuer)
      AND actor.identity_subject = sqlc.arg(identity_subject)
)
RETURNING *;

-- name: GetWebhookEndpoint :one
SELECT endpoint.*
FROM webhook_endpoints AS endpoint
INNER JOIN tenants AS tenant
    ON tenant.id = endpoint.tenant_id
WHERE endpoint.id = sqlc.arg(id)
  AND endpoint.tenant_id = sqlc.arg(tenant_id)
  AND endpoint.deleted_at IS NULL
  AND tenant.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
LIMIT 1;

-- name: ListWebhookEndpoints :many
SELECT endpoint.*
FROM webhook_endpoints AS endpoint
INNER JOIN tenants AS tenant
    ON tenant.id = endpoint.tenant_id
WHERE endpoint.tenant_id = sqlc.arg(tenant_id)
  AND endpoint.deleted_at IS NULL
  AND tenant.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY endpoint.created_at DESC;

-- name: UpdateWebhookEndpoint :one
UPDATE webhook_endpoints AS endpoint
SET
    name = sqlc.arg(name),
    url = sqlc.arg(url),
    subscribed_events = sqlc.arg(subscribed_events),
    updated_at = NOW()
FROM tenants AS tenant
WHERE endpoint.id = sqlc.arg(id)
  AND endpoint.tenant_id = sqlc.arg(tenant_id)
  AND tenant.id = endpoint.tenant_id
  AND tenant.status = 'active'
  AND endpoint.deleted_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND member.role IN ('owner', 'admin')
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING endpoint.*;

-- name: RotateWebhookEndpointSecret :one
UPDATE webhook_endpoints AS endpoint
SET
    secret_ciphertext = sqlc.arg(secret_ciphertext),
    secret_key_version = sqlc.arg(secret_key_version),
    updated_at = NOW()
FROM tenants AS tenant
WHERE endpoint.id = sqlc.arg(id)
  AND endpoint.tenant_id = sqlc.arg(tenant_id)
  AND tenant.id = endpoint.tenant_id
  AND tenant.status = 'active'
  AND endpoint.deleted_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND member.role IN ('owner', 'admin')
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING endpoint.*;

-- name: SetWebhookEndpointEnabled :one
UPDATE webhook_endpoints AS endpoint
SET
    enabled = sqlc.arg(enabled),
    disabled_at = CASE
        WHEN sqlc.arg(enabled)::boolean THEN NULL
        ELSE NOW()
    END,
    disabled_reason = CASE
        WHEN sqlc.arg(enabled)::boolean THEN NULL
        ELSE sqlc.arg(disabled_reason)
    END,
    consecutive_failures = CASE
        WHEN sqlc.arg(enabled)::boolean THEN 0
        ELSE endpoint.consecutive_failures
    END,
    last_failure_at = CASE
        WHEN sqlc.arg(enabled)::boolean THEN NULL
        ELSE endpoint.last_failure_at
    END,
    last_failure_reason = CASE
        WHEN sqlc.arg(enabled)::boolean THEN NULL
        ELSE endpoint.last_failure_reason
    END,
    updated_at = NOW()
FROM tenants AS tenant
WHERE endpoint.id = sqlc.arg(id)
  AND endpoint.tenant_id = sqlc.arg(tenant_id)
  AND tenant.id = endpoint.tenant_id
  AND tenant.status = 'active'
  AND endpoint.deleted_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND member.role IN ('owner', 'admin')
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING endpoint.*;

-- name: DeleteWebhookEndpoint :execrows
UPDATE webhook_endpoints AS endpoint
SET
    deleted_at = NOW(),
    secret_ciphertext = ''::bytea,
    enabled = FALSE,
    disabled_at = NOW(),
    disabled_reason = 'manual',
    updated_at = NOW()
FROM tenants AS tenant
WHERE endpoint.id = sqlc.arg(id)
  AND endpoint.tenant_id = sqlc.arg(tenant_id)
  AND tenant.id = endpoint.tenant_id
  AND tenant.status = 'active'
  AND endpoint.deleted_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = endpoint.tenant_id
        AND member.role IN ('owner', 'admin')
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  );

-- name: RecordWebhookEndpointFailure :one
UPDATE webhook_endpoints
SET
    consecutive_failures = consecutive_failures + 1,
    last_failure_at = NOW(),
    last_failure_reason = sqlc.arg(last_failure_reason),
    enabled = CASE
        WHEN consecutive_failures + 1 >= sqlc.arg(failure_threshold)::integer
            THEN FALSE
        ELSE enabled
    END,
    disabled_at = CASE
        WHEN consecutive_failures + 1 >= sqlc.arg(failure_threshold)::integer
            THEN NOW()
        ELSE disabled_at
    END,
    disabled_reason = CASE
        WHEN consecutive_failures + 1 >= sqlc.arg(failure_threshold)::integer
            THEN 'failure_threshold'
        ELSE disabled_reason
    END,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND enabled = TRUE
  AND deleted_at IS NULL
RETURNING *;

-- name: RecordWebhookEndpointSuccess :execrows
UPDATE webhook_endpoints
SET
    consecutive_failures = 0,
    last_failure_at = NULL,
    last_failure_reason = NULL,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL;

-- name: CreateWebhookEvent :one
INSERT INTO webhook_events (
    source_event_id,
    tenant_id,
    event_type,
    object_type,
    object_id,
    payload,
    occurred_at
)
VALUES (
    sqlc.arg(source_event_id),
    sqlc.arg(tenant_id),
    sqlc.arg(event_type),
    sqlc.arg(object_type),
    sqlc.arg(object_id),
    sqlc.arg(payload),
    sqlc.arg(occurred_at)
)
ON CONFLICT (source_event_id) DO NOTHING
RETURNING *;

-- name: GetWebhookEventBySourceID :one
SELECT *
FROM webhook_events
WHERE source_event_id = sqlc.arg(source_event_id)
LIMIT 1;

-- name: ListWebhookEvents :many
SELECT event.*
FROM webhook_events AS event
INNER JOIN tenants AS tenant
    ON tenant.id = event.tenant_id
WHERE event.tenant_id = sqlc.arg(tenant_id)
  AND tenant.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = event.tenant_id
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY event.occurred_at DESC, event.id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: CreateWebhookDeliveries :many
INSERT INTO webhook_deliveries (
    event_id,
    endpoint_id,
    endpoint_name,
    endpoint_url
)
SELECT
    sqlc.arg(event_id),
    endpoint.id,
    endpoint.name,
    endpoint.url
FROM webhook_endpoints AS endpoint
INNER JOIN webhook_events AS event
    ON event.id = sqlc.arg(event_id)
   AND event.tenant_id = endpoint.tenant_id
WHERE endpoint.tenant_id = sqlc.arg(tenant_id)
  AND endpoint.enabled = TRUE
  AND endpoint.deleted_at IS NULL
  AND endpoint.subscribed_events @> ARRAY[sqlc.arg(event_type)::text]
ON CONFLICT (event_id, endpoint_id) DO NOTHING
RETURNING *;

-- name: ClaimWebhookDeliveries :many
WITH candidates AS (
    SELECT delivery.id
    FROM webhook_deliveries AS delivery
    INNER JOIN webhook_endpoints AS endpoint
        ON endpoint.id = delivery.endpoint_id
    WHERE delivery.status IN ('pending', 'delivering')
      AND delivery.next_attempt_at <= NOW()
      AND (delivery.locked_until IS NULL OR delivery.locked_until <= NOW())
      AND endpoint.enabled = TRUE
      AND endpoint.deleted_at IS NULL
    ORDER BY delivery.next_attempt_at ASC, delivery.created_at ASC
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE OF delivery SKIP LOCKED
),
claimed AS (
    UPDATE webhook_deliveries AS delivery
    SET
        status = 'delivering',
        attempts = delivery.attempts + 1,
        last_attempt_at = NOW(),
        locked_at = NOW(),
        locked_until = sqlc.arg(locked_until),
        locked_by = sqlc.arg(worker_id)
    FROM candidates
    WHERE delivery.id = candidates.id
    RETURNING delivery.*
)
SELECT
    claimed.*,
    endpoint.secret_ciphertext,
    endpoint.secret_key_version
FROM claimed
INNER JOIN webhook_endpoints AS endpoint
    ON endpoint.id = claimed.endpoint_id;

-- name: MarkWebhookDeliveryDelivered :execrows
UPDATE webhook_deliveries
SET
    status = 'delivered',
    delivered_at = NOW(),
    response_status = sqlc.arg(response_status),
    response_body = sqlc.arg(response_body),
    last_error = NULL,
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'delivering'
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: RetryWebhookDelivery :execrows
UPDATE webhook_deliveries
SET
    status = 'pending',
    next_attempt_at = sqlc.arg(next_attempt_at),
    response_status = sqlc.narg(response_status),
    response_body = sqlc.narg(response_body),
    last_error = sqlc.arg(last_error),
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'delivering'
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: FailWebhookDelivery :execrows
UPDATE webhook_deliveries
SET
    status = 'failed',
    response_status = sqlc.narg(response_status),
    response_body = sqlc.narg(response_body),
    last_error = sqlc.arg(last_error),
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND status = 'delivering'
  AND locked_by = sqlc.arg(worker_id)
  AND locked_until > NOW();

-- name: ReplayWebhookDelivery :one
UPDATE webhook_deliveries AS delivery
SET
    status = 'pending',
    attempts = 0,
    replay_count = replay_count + 1,
    last_attempt_at = NULL,
    next_attempt_at = NOW(),
    delivered_at = NULL,
    response_status = NULL,
    response_body = NULL,
    last_error = NULL,
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL,
    updated_at = NOW()
WHERE delivery.id = sqlc.arg(id)
  AND delivery.status IN ('failed', 'delivered')
  AND EXISTS (
      SELECT 1
      FROM webhook_endpoints AS endpoint
      WHERE endpoint.id = delivery.endpoint_id
        AND endpoint.enabled = TRUE
        AND endpoint.deleted_at IS NULL
  )
  AND EXISTS (
      SELECT 1
      FROM webhook_events AS event
      INNER JOIN tenant_members AS member
          ON member.tenant_id = event.tenant_id
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE event.id = delivery.event_id
        AND member.tenant_id = sqlc.arg(tenant_id)
        AND member.role IN ('owner', 'admin')
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
RETURNING delivery.*;

-- name: ListWebhookDeliveriesByEvent :many
SELECT delivery.*
FROM webhook_deliveries AS delivery
INNER JOIN webhook_events AS event
    ON event.id = delivery.event_id
WHERE event.id = sqlc.arg(event_id)
  AND event.tenant_id = sqlc.arg(tenant_id)
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = event.tenant_id
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY delivery.created_at ASC;

-- name: ListWebhookDeliveriesByEndpoint :many
SELECT delivery.*
FROM webhook_deliveries AS delivery
INNER JOIN webhook_events AS event
    ON event.id = delivery.event_id
WHERE delivery.endpoint_id = sqlc.arg(endpoint_id)
  AND event.tenant_id = sqlc.arg(tenant_id)
  AND EXISTS (
      SELECT 1
      FROM tenant_members AS member
      INNER JOIN users AS actor
          ON actor.id = member.user_id
      WHERE member.tenant_id = event.tenant_id
        AND actor.identity_issuer = sqlc.arg(identity_issuer)
        AND actor.identity_subject = sqlc.arg(identity_subject)
  )
ORDER BY delivery.created_at DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: DeleteWebhookEventsBefore :execrows
DELETE FROM webhook_events
WHERE created_at < sqlc.arg(created_before);

-- name: CancelWebhookDeliveriesForEndpoint :execrows
UPDATE webhook_deliveries
SET
    status = 'failed',
    last_error = 'webhook endpoint was deleted',
    locked_at = NULL,
    locked_until = NULL,
    locked_by = NULL,
    updated_at = NOW()
WHERE endpoint_id = sqlc.arg(endpoint_id)
  AND status IN ('pending', 'delivering');
