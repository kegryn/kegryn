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
