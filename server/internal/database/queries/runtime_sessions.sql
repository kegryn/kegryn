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

