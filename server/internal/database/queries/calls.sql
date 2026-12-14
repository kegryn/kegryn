-- name: CreateCall :one
INSERT INTO calls (
    organization_id,
    direction,
    state,
    from_uri,
    to_uri,
    sip_call_id
) VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(direction),
    COALESCE(sqlc.narg(state), 'initiating'),
    sqlc.arg(from_uri),
    sqlc.arg(to_uri),
    sqlc.narg(sip_call_id)
)
RETURNING *;

-- name: GetCall :one
SELECT *
FROM calls
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
LIMIT 1;

-- name: GetCallBySIPCallID :one
SELECT *
FROM calls
WHERE organization_id = sqlc.arg(organization_id)
  AND sip_call_id = sqlc.arg(sip_call_id)
LIMIT 1;

-- name: GetCallLifecycleSnapshot :one
SELECT
    c.organization_id,
    c.trunk_id,
    c.direction,
    c.state,
    c.media_state,
    c.answered_at
FROM calls AS c
WHERE c.id = sqlc.arg(id)
LIMIT 1;

-- name: ListCalls :many
SELECT *
FROM calls
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(log_cutoff)::timestamptz IS NULL OR created_at >= sqlc.narg(log_cutoff)::timestamptz
       OR state NOT IN ('completed', 'failed', 'cancelled'))
  AND (sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text)
  AND (sqlc.narg(direction)::text IS NULL OR direction = sqlc.narg(direction)::text)
  AND (sqlc.narg(trunk_id)::uuid IS NULL OR trunk_id = sqlc.narg(trunk_id)::uuid)
  AND (sqlc.narg(created_from)::timestamptz IS NULL OR created_at >= sqlc.narg(created_from)::timestamptz)
  AND (sqlc.narg(created_before)::timestamptz IS NULL OR created_at < sqlc.narg(created_before)::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit)
OFFSET sqlc.arg(page_offset);


-- name: GetInboundCallContext :one
SELECT
    t.max_cps,
    t.max_concurrent_calls
FROM phone_numbers AS pn
JOIN trunks AS t
  ON t.id = pn.trunk_id
 AND t.organization_id = pn.organization_id
JOIN organizations AS o
  ON o.id = pn.organization_id
WHERE pn.id = sqlc.arg(phone_number_id)
  AND pn.organization_id = sqlc.arg(organization_id)
  AND pn.number = sqlc.arg(called_number)
  AND pn.trunk_id = sqlc.arg(trunk_id)
  AND pn.status = 'active'
  AND pn.voice_enabled = true
  AND t.status = 'active'
  AND t.inbound_enabled = true
  AND o.status = 'active'
  AND o.deleted_at IS NULL
LIMIT 1;

-- name: SetCallRouteAttribution :one
UPDATE calls
SET
    trunk_id = sqlc.arg(trunk_id),
    trunk_endpoint_id = sqlc.arg(trunk_endpoint_id),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
RETURNING *;

-- name: SetOutboundCallSIPCallID :one
-- Bind the OpenSIPS SIP dialog identity after asynchronous origination.
-- Replayed events with the same identity are idempotent; a different Call-ID
-- must never overwrite a previously attributed dialog.
UPDATE calls
SET
    sip_call_id = sqlc.arg(sip_call_id),
    updated_at = CASE WHEN sip_call_id IS NULL THEN NOW() ELSE updated_at END
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND direction = 'outbound'
  AND (sip_call_id IS NULL OR sip_call_id = sqlc.arg(sip_call_id))
RETURNING id;

-- name: UpdateCallState :one
UPDATE calls
SET
    state = sqlc.arg(state),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
RETURNING *;

-- name: MarkCallRinging :one
UPDATE calls
SET state = 'ringing', updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state = 'initiating'
RETURNING *;

-- name: MarkCallAnswered :one
UPDATE calls
SET
    state = 'answered',
    answered_at = COALESCE(answered_at, NOW()),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state IN ('initiating', 'ringing')
RETURNING *;

-- name: MarkCallActive :one
UPDATE calls
SET state = 'active', updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state IN ('answered', 'ringing')
RETURNING *;

-- name: MarkCallHeld :one
UPDATE calls
SET
    media_state = 'held',
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state IN ('answered', 'active')
  AND media_state = 'active'
RETURNING *;

-- name: MarkCallResumed :one
UPDATE calls
SET
    media_state = 'active',
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state IN ('answered', 'active')
  AND media_state = 'held'
RETURNING *;

-- name: MarkCallCompleted :one
UPDATE calls
SET
    state = 'completed',
    ended_at = COALESCE(ended_at, NOW()),
    hangup_reason = COALESCE(sqlc.narg(hangup_reason), hangup_reason),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state NOT IN ('completed', 'failed', 'cancelled')
RETURNING *;

-- name: MarkCallFailed :one
UPDATE calls
SET
    state = 'failed',
    ended_at = COALESCE(ended_at, NOW()),
    hangup_reason = COALESCE(sqlc.narg(hangup_reason), hangup_reason),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state NOT IN ('completed', 'failed', 'cancelled')
RETURNING *;

-- name: MarkCallCancelled :one
UPDATE calls
SET
    state = 'cancelled',
    ended_at = COALESCE(ended_at, NOW()),
    hangup_reason = COALESCE(sqlc.narg(hangup_reason), hangup_reason),
    updated_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND state IN ('initiating', 'ringing')
RETURNING *;

-- name: GetBillingCallEnd :one
SELECT ended_at
FROM calls
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id);
