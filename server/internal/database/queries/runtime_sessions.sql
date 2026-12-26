-- name: GetRuntimeSession :one
SELECT *
FROM runtime_sessions
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
LIMIT 1;

-- name: SetAdmissionIsolation :exec
-- Counting after the organization lock must see the previous holder's commit.
SET TRANSACTION ISOLATION LEVEL READ COMMITTED;

-- name: AdmitRuntimeSession :one
WITH admitted AS (
UPDATE runtime_sessions AS s
SET
    state = 'starting',
    runtime_instance_id = sqlc.arg(runtime_instance_id),
    allow_knowledge_search = sqlc.arg(knowledge_enabled)::boolean AND EXISTS (
        SELECT 1 FROM agent_knowledge a
        WHERE a.organization_id = s.organization_id AND a.agent_id = s.agent_id
    )
WHERE s.organization_id = sqlc.arg(organization_id)
  AND s.id = sqlc.arg(id)
  AND s.generation = sqlc.arg(generation)
  AND s.state = 'pending'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND EXISTS (
      SELECT 1
      FROM calls AS c
      WHERE c.id = s.call_id
        AND c.organization_id = s.organization_id
        AND (c.state IN ('answered', 'active') OR (c.state='ringing' AND c.direction='inbound' AND c.id=s.id))
  )
  AND EXISTS (
      SELECT 1
      FROM runtime_instances AS i
      WHERE i.id = sqlc.arg(runtime_instance_id)
        AND i.status = 'registered'
  )
RETURNING s.*
), knowledge_binding AS (
    INSERT INTO agent_tools (organization_id, agent_id, name, operation, tool_version, configuration)
    SELECT organization_id, agent_id, 'search_knowledge', 'read', 1, '{}'::jsonb
    FROM admitted WHERE allow_knowledge_search
    ON CONFLICT (agent_id, name, operation) WHERE status = 'active' AND deleted_at IS NULL
    DO UPDATE SET name = EXCLUDED.name
    RETURNING *
), knowledge_snapshot AS (
    INSERT INTO runtime_session_tools (session_id, organization_id, agent_id, tool_id, name, tool_version, operation)
    SELECT s.id, b.organization_id, b.agent_id, b.tool_id, b.name, b.tool_version, b.operation
    FROM admitted s
    JOIN knowledge_binding b ON b.agent_id = s.agent_id AND b.organization_id = s.organization_id
    ON CONFLICT DO NOTHING
)
SELECT * FROM admitted;

-- name: ActivateRuntimeSession :one
UPDATE runtime_sessions
SET state = 'active',
    started_at = COALESCE(started_at, statement_timestamp())
WHERE runtime_sessions.organization_id = sqlc.arg(organization_id)
  AND runtime_sessions.id = sqlc.arg(id)
  AND runtime_sessions.generation = sqlc.arg(generation)
  AND runtime_sessions.runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND runtime_sessions.state = 'starting'
  AND EXISTS (
      SELECT 1 FROM runtime_instances i
      WHERE i.id = runtime_sessions.runtime_instance_id
        AND i.status IN ('registered', 'draining')
  )
  AND runtime_sessions.updated_at > statement_timestamp() - interval '30 seconds'
  AND EXISTS (SELECT 1 FROM calls c WHERE c.id = runtime_sessions.call_id
      AND c.organization_id = runtime_sessions.organization_id
      AND (c.state IN ('answered','active') OR (c.state='ringing' AND c.direction='inbound' AND c.id=runtime_sessions.id)) AND c.ended_at IS NULL)
RETURNING *;

-- name: StopRuntimeSession :one
UPDATE runtime_sessions
SET state = 'stopping'
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND state IN ('starting', 'active')
  AND updated_at > statement_timestamp() - interval '30 seconds'
RETURNING *;

-- name: CompleteRuntimeSession :one
UPDATE runtime_sessions
SET state = 'completed',
    -- Stop retries and worker cleanup must not extend billable time.
    ended_at = GREATEST(started_at, LEAST(updated_at, (
        SELECT c.ended_at FROM calls c
        WHERE c.id = runtime_sessions.call_id
          AND c.organization_id = runtime_sessions.organization_id
    )))
WHERE runtime_sessions.organization_id = sqlc.arg(organization_id)
  AND runtime_sessions.id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND runtime_sessions.state = 'stopping'
RETURNING *;

-- name: ReleaseRejectedAdmission :one
WITH unreserved AS (
    DELETE FROM recordings AS r
    USING runtime_sessions AS s
    WHERE r.id = s.id AND r.organization_id = s.organization_id
      AND r.status = 'reserved'
      AND s.id = sqlc.arg(id)
      AND s.organization_id = sqlc.arg(organization_id)
      AND s.generation = sqlc.arg(generation)
      AND s.runtime_instance_id = sqlc.arg(runtime_instance_id)
      AND s.state = 'starting'
)
UPDATE runtime_sessions AS target
SET state = 'pending',
    runtime_instance_id = NULL,
    generation = target.generation + 1
WHERE target.organization_id = sqlc.arg(organization_id)
  AND target.id = sqlc.arg(id)
  AND target.generation = sqlc.arg(generation)
  AND target.runtime_instance_id = sqlc.arg(runtime_instance_id)
  AND target.state = 'starting'
  AND target.updated_at > statement_timestamp() - interval '30 seconds'
RETURNING target.*;

-- name: ListRuntimeRecoveryCandidates :many
SELECT s.*
FROM runtime_sessions AS s
JOIN calls AS c
  ON c.id = s.call_id AND c.organization_id = s.organization_id
WHERE s.state IN ('pending', 'starting', 'active', 'stopping')
  AND (
      s.updated_at < statement_timestamp() - interval '30 seconds'
      OR (s.state <> 'stopping' AND c.state IN ('completed', 'failed', 'cancelled'))
  )
ORDER BY s.updated_at, s.id
LIMIT sqlc.arg(batch_size);

-- name: FenceOrphanedRuntimeSession :one
UPDATE runtime_sessions AS s
SET generation = s.generation + 1,
    state = CASE
        WHEN s.state = 'stopping' THEN 'completed'
        WHEN c.state IN ('completed', 'failed', 'cancelled') THEN 'cancelled'
        ELSE 'failed'
    END,
    -- A lost worker proves usage only through its last heartbeat.
    ended_at = GREATEST(s.started_at, LEAST(c.ended_at, CASE
        WHEN s.state = 'stopping' OR s.updated_at < statement_timestamp() - interval '30 seconds'
            THEN s.updated_at
        ELSE statement_timestamp()
    END))
FROM calls AS c
WHERE s.id = sqlc.arg(id)
  AND s.organization_id = sqlc.arg(organization_id)
  AND s.generation = sqlc.arg(generation)
  AND s.runtime_instance_id IS NOT DISTINCT FROM sqlc.narg(runtime_instance_id)::uuid
  AND s.updated_at = sqlc.arg(observed_updated_at)
  AND s.state = sqlc.arg(observed_state)
  AND s.state IN ('pending', 'starting', 'active', 'stopping')
  AND c.id = s.call_id AND c.organization_id = s.organization_id
  AND (
      s.updated_at < statement_timestamp() - interval '30 seconds'
      OR (s.state <> 'stopping' AND c.state IN ('completed', 'failed', 'cancelled'))
  )
RETURNING s.*;

-- name: RenewRuntimeSession :one
UPDATE runtime_sessions s
SET updated_at = statement_timestamp()
FROM calls c, runtime_instances i
WHERE s.id = sqlc.arg(session_id)
  AND s.generation = sqlc.arg(generation)
  AND s.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND i.id = s.runtime_instance_id
  AND i.status IN ('registered', 'draining')
  AND s.state = 'active'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.id = s.call_id
  AND c.organization_id = s.organization_id
  AND c.ended_at IS NULL
  AND (
      c.state IN ('answered', 'active')
      OR (c.state = 'ringing' AND c.direction = 'inbound' AND c.id = s.id)
  )
RETURNING s.*;

-- name: EnsureRuntimeSession :one
WITH created AS (
INSERT INTO runtime_sessions (
    id,
    organization_id,
    call_id,
    agent_id,
    instructions,
    model_configuration,
    allow_call_status
)
SELECT sqlc.arg(session_id), c.organization_id, c.id, a.id,
    a.instructions, a.model_configuration, a.allow_call_status
FROM calls c
JOIN configured_agents a
  ON a.organization_id = c.organization_id
 AND a.ready
 AND a.deleted_at IS NULL
 AND a.model_configuration IS NOT NULL
WHERE c.id = sqlc.arg(call_id)
  AND c.organization_id = sqlc.arg(organization_id)
  AND (
      c.state IN ('answered', 'active')
      OR (
          c.state = 'ringing'
          AND c.direction = 'inbound'
          AND c.id = sqlc.arg(session_id)
      )
  )
  AND c.ended_at IS NULL
  AND a.id = sqlc.arg(agent_id)
ON CONFLICT DO NOTHING
RETURNING *
), bindings AS (
    INSERT INTO runtime_session_tools (session_id, organization_id, agent_id, tool_id, name, tool_version, operation)
    SELECT s.id, s.organization_id, s.agent_id, b.tool_id, b.name, b.tool_version, b.operation
    FROM created s
    JOIN agent_tools b ON b.agent_id = s.agent_id AND b.organization_id = s.organization_id
    WHERE b.name = 'call_status' AND b.operation = 'read'
      AND b.status = 'active' AND b.deleted_at IS NULL
)
SELECT * FROM created;

-- name: RegisterRuntimeBoot :exec
INSERT INTO runtime_instances (id, identity, endpoint)
VALUES (sqlc.arg(instance_id), sqlc.arg(identity), sqlc.arg(endpoint))
ON CONFLICT DO NOTHING;

-- name: CancelPendingSession :one
UPDATE runtime_sessions
SET
    state = 'cancelled',
    ended_at = statement_timestamp()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND state = 'pending'
RETURNING *;

-- name: GetSessionStatus :one
SELECT id, organization_id, call_id, agent_id, runtime_instance_id,
    state, generation, started_at, ended_at, created_at, updated_at
FROM runtime_sessions
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id);

-- name: FailUnfundedSession :one
UPDATE runtime_sessions
SET
    state = 'failed',
    ended_at = statement_timestamp(),
    generation = generation + 1
WHERE id = sqlc.arg(id)
  AND generation = sqlc.arg(generation)
  AND state = 'active'
RETURNING *;

-- name: CountBillingCalls :one
SELECT COUNT(DISTINCT call_id)
FROM runtime_sessions
WHERE organization_id = sqlc.arg(organization_id)
  AND state IN ('starting', 'active', 'stopping');

-- name: RuntimeAssignmentState :one
SELECT s.organization_id, s.state
FROM runtime_sessions s
JOIN calls c ON c.id = s.call_id AND c.organization_id = s.organization_id
JOIN runtime_instances i ON i.id = s.runtime_instance_id
WHERE s.id = sqlc.arg(session_id)
  AND s.generation = sqlc.arg(generation)
  AND s.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND i.status IN ('registered', 'draining')
  AND s.state IN ('starting', 'active')
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.ended_at IS NULL
  AND (
      c.state IN ('answered', 'active')
      OR (c.state = 'ringing' AND c.direction = 'inbound' AND c.id = s.id)
  )
  AND traffic_live(s.organization_id, s.call_id);
