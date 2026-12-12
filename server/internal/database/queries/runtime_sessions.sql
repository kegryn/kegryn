-- name: CreateRuntimeSession :one
INSERT INTO runtime_sessions (
    organization_id,
    call_id,
    agent_version_id
) VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(call_id),
    sqlc.arg(agent_version_id)
)
RETURNING *;

-- name: GetRuntimeSession :one
SELECT *
FROM runtime_sessions
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
LIMIT 1;

-- name: AdmitRuntimeSession :one
UPDATE runtime_sessions AS s
SET
    state = 'starting',
    runtime_instance_id = sqlc.arg(runtime_instance_id)
WHERE s.organization_id = sqlc.arg(organization_id)
  AND s.id = sqlc.arg(id)
  AND s.generation = sqlc.arg(generation)
  AND s.state = 'pending'
  AND EXISTS (
      SELECT 1
      FROM calls AS c
      WHERE c.id = s.call_id
        AND c.organization_id = s.organization_id
        AND c.state IN ('answered', 'active')
  )
  AND EXISTS (
      SELECT 1
      FROM runtime_instances AS i
      WHERE i.id = sqlc.arg(runtime_instance_id)
        AND i.status = 'registered'
  )
RETURNING s.*;

-- name: ActivateRuntimeSession :one
UPDATE runtime_sessions
SET state = 'active',
    started_at = COALESCE(started_at, NOW())
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND state = 'starting'
RETURNING *;

-- name: StopRuntimeSession :one
UPDATE runtime_sessions
SET state = 'stopping'
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND state = 'active'
RETURNING *;

-- name: CompleteRuntimeSession :one
UPDATE runtime_sessions
SET state = 'completed',
    ended_at = NOW()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND state = 'stopping'
RETURNING *;

-- name: ListRuntimeRecoveryCandidates :many
SELECT s.*
FROM runtime_sessions AS s
JOIN calls AS c
  ON c.id = s.call_id
 AND c.organization_id = s.organization_id
WHERE s.state IN ('pending', 'starting', 'active', 'stopping')
  AND (
      c.state IN ('completed', 'failed', 'cancelled')
      OR s.updated_at < sqlc.arg(stale_before)
  )
ORDER BY s.updated_at, s.id
LIMIT sqlc.arg(batch_size);

-- name: FenceOrphanedRuntimeSession :one
UPDATE runtime_sessions
SET
    generation = generation + 1,
    state = 'failed',
    ended_at = statement_timestamp()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id IS NOT DISTINCT FROM sqlc.narg(runtime_instance_id)::uuid
  AND updated_at = sqlc.arg(observed_updated_at)
  AND state IN ('starting', 'active', 'stopping')
RETURNING *;

-- name: CancelEndedCallRuntimeSession :one
UPDATE runtime_sessions AS s
SET
    generation = s.generation + 1,
    state = 'cancelled',
    ended_at = statement_timestamp()
WHERE s.id = sqlc.arg(id)
  AND s.organization_id = sqlc.arg(organization_id)
  AND s.generation = sqlc.arg(generation)
  AND s.state IN ('pending', 'starting', 'active', 'stopping')
  AND EXISTS (
      SELECT 1
      FROM calls AS c
      WHERE c.id = s.call_id
        AND c.organization_id = s.organization_id
        AND c.state IN ('completed', 'failed', 'cancelled')
  )
RETURNING s.*;
