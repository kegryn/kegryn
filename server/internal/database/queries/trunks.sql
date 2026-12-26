-- name: CreateTrunk :one
INSERT INTO trunks (
    id,
    organization_id,
    carrier_id,
    name,
    direction,
    status,
    outbound_auth_method,
    auth_username,
    auth_realm,
    auth_secret_ciphertext,
    inbound_enabled,
    inbound_auth_method,
    inbound_username,
    inbound_realm,
    inbound_secret_ciphertext,
    max_cps,
    max_concurrent_calls,
    codecs
)
SELECT
    sqlc.arg(id) AS id,
    sqlc.arg(organization_id) AS organization_id,
    c.id AS carrier_id,
    sqlc.arg(name) AS name,
    COALESCE(sqlc.narg(direction), 'bidirectional') AS direction,
    COALESCE(sqlc.narg(status), 'active') AS status,
    COALESCE(sqlc.narg(outbound_auth_method), 'none') AS outbound_auth_method,
    sqlc.narg(auth_username) AS auth_username,
    sqlc.narg(auth_realm) AS auth_realm,
    sqlc.narg(auth_secret_ciphertext) AS auth_secret_ciphertext,
    COALESCE(sqlc.narg(inbound_enabled), false) AS inbound_enabled,
    COALESCE(sqlc.narg(inbound_auth_method), 'ip') AS inbound_auth_method,
    sqlc.narg(inbound_username) AS inbound_username,
    sqlc.narg(inbound_realm) AS inbound_realm,
    sqlc.narg(inbound_secret_ciphertext) AS inbound_secret_ciphertext,
    COALESCE(sqlc.narg(max_cps), 10) AS max_cps,
    COALESCE(sqlc.narg(max_concurrent_calls), 100) AS max_concurrent_calls,
    COALESCE(sqlc.narg(codecs), ARRAY['PCMU','PCMA']::TEXT[]) AS codecs
FROM organizations AS o
JOIN carriers AS c ON c.organization_id = o.id
WHERE o.id = sqlc.arg(organization_id)
  AND c.id = sqlc.arg(carrier_id)
  AND o.status = 'active'
  AND o.deleted_at IS NULL
RETURNING *;

-- name: InsertTrunkDigestCredential :exec
INSERT INTO trunk_digest_credentials (
    trunk_id,
    organization_id,
    direction,
    ha1_md5
)
SELECT
    t.id,
    t.organization_id,
    sqlc.arg(direction)::TEXT,
    sqlc.arg(ha1_md5)::TEXT
FROM trunks AS t
WHERE t.id = sqlc.arg(trunk_id)
  AND t.organization_id = sqlc.arg(organization_id);

-- name: GetTrunkByID :one
SELECT *
FROM trunks
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
LIMIT 1;

-- name: ListTrunksByOrganizationID :many
SELECT *
FROM trunks
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(direction)::text IS NULL OR direction = sqlc.narg(direction)::text)
  AND (sqlc.narg(inbound_enabled)::boolean IS NULL OR inbound_enabled = sqlc.narg(inbound_enabled)::boolean)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at < sqlc.narg(date_to))
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:asc' THEN created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:desc' THEN created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:asc' THEN name END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:desc' THEN name END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:asc' THEN status END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:desc' THEN status END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: UpdateTrunk :one
UPDATE trunks
SET
    name = COALESCE(sqlc.narg(name), name),
    direction = COALESCE(sqlc.narg(direction), direction),
    status = COALESCE(sqlc.narg(status), status),
    inbound_enabled = COALESCE(sqlc.narg(inbound_enabled), inbound_enabled),
    max_cps = COALESCE(sqlc.narg(max_cps), max_cps),
    max_concurrent_calls = COALESCE(sqlc.narg(max_concurrent_calls), max_concurrent_calls),
    codecs = COALESCE(sqlc.narg(codecs), codecs),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: DisableTrunk :one
UPDATE trunks
SET status = 'disabled',
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND status = 'active'
RETURNING *;

-- name: SetTrunkOutboundDigestAuth :exec
WITH updated AS (
    UPDATE trunks AS t
    SET outbound_auth_method = 'digest',
        auth_username = sqlc.narg(auth_username),
        auth_realm = sqlc.narg(auth_realm),
        auth_secret_ciphertext = sqlc.narg(auth_secret_ciphertext),
        updated_at = NOW()
    WHERE t.id = sqlc.arg(id)
      AND t.organization_id = sqlc.arg(organization_id)
    RETURNING t.id, t.organization_id
)
INSERT INTO trunk_digest_credentials (
    trunk_id,
    organization_id,
    direction,
    ha1_md5
)
SELECT
    updated.id,
    updated.organization_id,
    'outbound',
    sqlc.narg(auth_ha1_md5)
FROM updated
ON CONFLICT (trunk_id, direction)
DO UPDATE SET
    ha1_md5 = EXCLUDED.ha1_md5,
    updated_at = NOW();

-- name: ClearTrunkOutboundAuth :exec
WITH updated AS (
    UPDATE trunks AS t
    SET outbound_auth_method = 'none',
        auth_username = NULL,
        auth_realm = NULL,
        auth_secret_ciphertext = NULL,
        updated_at = NOW()
    WHERE t.id = sqlc.arg(id)
      AND t.organization_id = sqlc.arg(organization_id)
    RETURNING t.id
)
DELETE FROM trunk_digest_credentials AS d
USING updated
WHERE d.trunk_id = updated.id
  AND d.direction = 'outbound';

-- name: SetTrunkInboundDigestAuth :exec
WITH updated AS (
    UPDATE trunks AS t
    SET inbound_auth_method = 'digest',
        inbound_username = sqlc.narg(inbound_username),
        inbound_realm = sqlc.narg(inbound_realm),
        inbound_secret_ciphertext = sqlc.narg(inbound_secret_ciphertext),
        updated_at = NOW()
    WHERE t.id = sqlc.arg(id)
      AND t.organization_id = sqlc.arg(organization_id)
    RETURNING t.id, t.organization_id
)
INSERT INTO trunk_digest_credentials (
    trunk_id,
    organization_id,
    direction,
    ha1_md5
)
SELECT
    updated.id,
    updated.organization_id,
    'inbound',
    sqlc.narg(inbound_ha1_md5)
FROM updated
ON CONFLICT (trunk_id, direction)
DO UPDATE SET
    ha1_md5 = EXCLUDED.ha1_md5,
    updated_at = NOW();

-- name: SetTrunkInboundIPAuth :exec
WITH updated AS (
    UPDATE trunks AS t
    SET inbound_auth_method = 'ip',
        inbound_username = NULL,
        inbound_realm = NULL,
        inbound_secret_ciphertext = NULL,
        updated_at = NOW()
    WHERE t.id = sqlc.arg(id)
      AND t.organization_id = sqlc.arg(organization_id)
    RETURNING t.id
)
DELETE FROM trunk_digest_credentials AS d
USING updated
WHERE d.trunk_id = updated.id
  AND d.direction = 'inbound';

-- name: CreateTrunkSourceIP :one
INSERT INTO trunk_source_ips (
    organization_id,
    trunk_id,
    cidr
)
SELECT
    t.organization_id AS organization_id,
    t.id AS trunk_id,
    sqlc.arg(cidr) AS cidr
FROM trunks AS t
WHERE t.id = sqlc.arg(trunk_id)
  AND t.organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: GetTrunkInboundAuth :one
SELECT t.inbound_auth_method AS method, t.inbound_username AS username, t.inbound_realm AS realm,
       ARRAY(
           SELECT src.cidr::text
           FROM trunk_source_ips AS src
           WHERE src.trunk_id = t.id AND src.organization_id = t.organization_id
             AND t.inbound_auth_method = 'ip'
           ORDER BY src.cidr
       )::text[] AS source_ips
FROM trunks AS t
WHERE t.id = sqlc.arg(id)
  AND t.organization_id = sqlc.arg(organization_id);

-- name: DeleteTrunkSourceIPs :exec
DELETE FROM trunk_source_ips
WHERE trunk_id = sqlc.arg(trunk_id)
  AND organization_id = sqlc.arg(organization_id);

-- name: CreateTrunkEndpoint :one
INSERT INTO trunk_endpoints (
    organization_id,
    trunk_id,
    host,
    port,
    transport,
    direction,
    priority,
    weight,
    enabled
)
SELECT
    t.organization_id AS organization_id,
    t.id AS trunk_id,
    sqlc.arg(host) AS host,
    COALESCE(sqlc.narg(port), 5060) AS port,
    COALESCE(sqlc.narg(transport), 'udp') AS transport,
    COALESCE(sqlc.narg(direction), 'bidirectional') AS direction,
    COALESCE(sqlc.narg(priority), 10) AS priority,
    COALESCE(sqlc.narg(weight), 100) AS weight,
    COALESCE(sqlc.narg(enabled), true) AS enabled
FROM trunks AS t
WHERE t.id = sqlc.arg(trunk_id)
  AND t.organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: GetTrunkEndpointByID :one
SELECT te.*
FROM trunk_endpoints AS te
JOIN trunks AS t
  ON t.id = te.trunk_id
 AND t.organization_id = te.organization_id
WHERE te.id = sqlc.arg(id)
  AND te.trunk_id = sqlc.arg(trunk_id)
  AND te.organization_id = sqlc.arg(organization_id)
LIMIT 1;

-- name: ListTrunkEndpoints :many
SELECT te.*
FROM trunk_endpoints AS te
JOIN trunks AS t
  ON t.id = te.trunk_id
 AND t.organization_id = te.organization_id
WHERE te.trunk_id = sqlc.arg(trunk_id)
  AND te.organization_id = sqlc.arg(organization_id)
ORDER BY te.priority ASC, te.weight DESC, te.created_at ASC;

-- name: UpdateTrunkEndpoint :one
UPDATE trunk_endpoints AS te
SET
    host = COALESCE(sqlc.narg(host), te.host),
    port = COALESCE(sqlc.narg(port), te.port),
    transport = COALESCE(sqlc.narg(transport), te.transport),
    direction = COALESCE(sqlc.narg(direction), te.direction),
    priority = COALESCE(sqlc.narg(priority), te.priority),
    weight = COALESCE(sqlc.narg(weight), te.weight),
    enabled = COALESCE(sqlc.narg(enabled), te.enabled),
    health_status = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN 'unknown'
        ELSE te.health_status
    END,
    consecutive_failures = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN 0
        ELSE te.consecutive_failures
    END,
    last_checked_at = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN NULL
        ELSE te.last_checked_at
    END,
    last_response_code = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN NULL
        ELSE te.last_response_code
    END,
    last_latency_ms = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN NULL
        ELSE te.last_latency_ms
    END,
    last_error = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN NULL
        ELSE te.last_error
    END,
    cooldown_until = CASE
        WHEN sqlc.narg(host)::TEXT IS NOT NULL
          OR sqlc.narg(port)::INTEGER IS NOT NULL
          OR sqlc.narg(transport)::TEXT IS NOT NULL THEN NULL
        ELSE te.cooldown_until
    END,
    updated_at = NOW()
FROM trunks AS t
WHERE te.id = sqlc.arg(id)
  AND te.trunk_id = sqlc.arg(trunk_id)
  AND te.organization_id = sqlc.arg(organization_id)
  AND t.id = te.trunk_id
  AND t.organization_id = te.organization_id
RETURNING te.*;

-- name: DeleteTrunkEndpoint :one
DELETE FROM trunk_endpoints AS te
USING trunks AS t
WHERE te.id = sqlc.arg(id)
  AND te.trunk_id = sqlc.arg(trunk_id)
  AND te.organization_id = sqlc.arg(organization_id)
  AND t.id = te.trunk_id
  AND t.organization_id = te.organization_id
RETURNING te.*;

-- name: GetActiveOutboundTrunkEndpoint :one
SELECT te.*
FROM trunk_endpoints AS te
JOIN trunks AS t
  ON t.id = te.trunk_id
 AND t.organization_id = te.organization_id
WHERE t.id = sqlc.arg(trunk_id)
  AND t.organization_id = sqlc.arg(organization_id)
  AND t.status = 'active'
  AND t.direction IN ('outbound', 'bidirectional')
  AND te.enabled = true
  AND te.direction IN ('outbound', 'bidirectional')
  AND te.health_status <> 'unhealthy'
ORDER BY te.priority ASC, te.weight DESC, te.created_at ASC
LIMIT 1;

-- name: ListTrunkEndpointsForHealthCheck :many
WITH due AS (
    SELECT te.id
    FROM trunk_endpoints AS te
    JOIN trunks AS t
      ON t.id = te.trunk_id
     AND t.organization_id = te.organization_id
    WHERE te.enabled = true
      AND t.status = 'active'
      AND (te.cooldown_until IS NULL OR te.cooldown_until <= sqlc.arg(checked_at))
      AND (te.last_checked_at IS NULL OR te.last_checked_at <= sqlc.arg(due_before))
    ORDER BY te.last_checked_at ASC NULLS FIRST
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE OF te SKIP LOCKED
)
UPDATE trunk_endpoints AS te
SET last_checked_at = sqlc.arg(checked_at)
FROM due
WHERE te.id = due.id
RETURNING te.*;

-- name: MarkTrunkEndpointHealthy :one
UPDATE trunk_endpoints
SET
    health_status = 'healthy',
    consecutive_failures = 0,
    last_checked_at = sqlc.arg(checked_at),
    last_response_code = sqlc.arg(response_code),
    last_latency_ms = sqlc.arg(latency_ms),
    last_error = NULL,
    cooldown_until = NULL
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: MarkTrunkEndpointProbeFailed :one
UPDATE trunk_endpoints
SET
    consecutive_failures = consecutive_failures + 1,
    health_status = CASE
        WHEN consecutive_failures + 1 >= sqlc.arg(failure_threshold) THEN 'unhealthy'
        ELSE health_status
    END,
    last_checked_at = sqlc.arg(checked_at),
    last_response_code = NULL,
    last_latency_ms = sqlc.arg(latency_ms),
    last_error = sqlc.arg(last_error),
    cooldown_until = CASE
        WHEN consecutive_failures + 1 >= sqlc.arg(failure_threshold)
            THEN sqlc.arg(cooldown_until)::TIMESTAMPTZ
        ELSE NULL
    END
WHERE id = sqlc.arg(id)
RETURNING *;

