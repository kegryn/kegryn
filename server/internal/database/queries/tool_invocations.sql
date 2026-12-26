-- name: AuthorizeToolInvocation :one
INSERT INTO tool_invocations (
    organization_id, session_id, agent_id, tool_id, tool_version, tool_name,
    operation, task_id, session_generation, arguments_digest,
    state, authorized_at, expires_at
)
SELECT t.organization_id, t.session_id, t.agent_id, t.tool_id, t.tool_version, t.name,
       t.operation, sqlc.arg(task_id), t.generation, sqlc.arg(arguments_digest),
       'authorized', statement_timestamp(), statement_timestamp() + t.ttl_seconds * interval '1 second'
FROM live_call_tools t
WHERE t.session_id = sqlc.arg(session_id)
  AND t.organization_id = sqlc.arg(organization_id)
  AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND t.call_id = sqlc.arg(call_id)
  AND traffic_live(t.organization_id, t.call_id)
  AND (t.name <> 'search_knowledge' OR EXISTS (
      SELECT 1 FROM agent_knowledge a
      WHERE a.organization_id = t.organization_id AND a.agent_id = t.agent_id
  ))
  AND t.agent_id = sqlc.arg(agent_id)
  AND t.generation = sqlc.arg(session_generation)
  AND EXISTS (
      SELECT 1 FROM billing_reservations r
      WHERE r.organization_id = t.organization_id AND r.call_id = t.call_id
        AND r.expires_at > statement_timestamp()
  )
  AND t.name = sqlc.arg(tool_name)
  AND t.operation = sqlc.arg(operation)
  AND t.ttl_seconds IS NOT NULL
  AND (NOT t.custom_policy OR sqlc.arg(allow_custom_policy)::boolean)
FOR SHARE OF t
ON CONFLICT (session_id, task_id) DO NOTHING
RETURNING *;

-- name: ConsumeToolInvocation :one
WITH live AS (
    SELECT t.* FROM live_call_tools t
    WHERE t.session_id = sqlc.arg(session_id)
      AND t.organization_id = sqlc.arg(organization_id)
      AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
      AND t.call_id = sqlc.arg(call_id)
      AND traffic_live(t.organization_id, t.call_id)
      AND (t.name <> 'search_knowledge' OR EXISTS (
          SELECT 1 FROM agent_knowledge a
          WHERE a.organization_id = t.organization_id AND a.agent_id = t.agent_id
      ))
      AND t.agent_id = sqlc.arg(agent_id)
      AND t.generation = sqlc.arg(session_generation)
      AND (NOT t.custom_policy OR sqlc.arg(allow_custom_policy)::boolean)
    FOR SHARE OF t
)
UPDATE tool_invocations AS i
SET state = 'executing',
    consumed_at = statement_timestamp()
FROM live
WHERE i.id = sqlc.arg(id)
  AND i.session_id = live.session_id
  AND i.organization_id = live.organization_id
  AND i.agent_id = live.agent_id
  AND i.tool_id = live.tool_id
  AND i.tool_version = live.tool_version AND i.tool_version = sqlc.arg(tool_version)
  AND i.tool_name = live.name AND i.tool_name = sqlc.arg(tool_name)
  AND i.operation = live.operation
  AND i.session_generation = live.generation
  AND i.task_id = sqlc.arg(task_id)
  AND i.arguments_digest = sqlc.arg(arguments_digest)
  AND i.state = 'authorized'
  AND i.expires_at > clock_timestamp()
  AND i.expires_at = i.authorized_at + live.ttl_seconds * interval '1 second'
RETURNING live.call_state;

-- name: FinishToolInvocation :exec
UPDATE tool_invocations
SET state = sqlc.arg(state), completed_at = clock_timestamp()
WHERE id = sqlc.arg(id) AND state = 'executing';

-- name: ExpireUnusedToolGrants :execrows
WITH stale AS (
    SELECT id FROM tool_invocations
    WHERE state = 'authorized' AND expires_at <= statement_timestamp()
    ORDER BY expires_at, id
    LIMIT 100
    FOR UPDATE SKIP LOCKED
)
UPDATE tool_invocations i
SET state = 'expired', completed_at = statement_timestamp()
FROM stale
WHERE i.id = stale.id AND i.state = 'authorized';

-- name: FailInterruptedReadTools :execrows
WITH stale AS (
    SELECT id FROM tool_invocations
    WHERE state = 'executing' AND operation = 'read'
      AND consumed_at <= statement_timestamp() - interval '30 seconds'
    ORDER BY consumed_at, id
    LIMIT 100
    FOR UPDATE SKIP LOCKED
)
UPDATE tool_invocations i
SET state = 'failed', completed_at = statement_timestamp()
FROM stale
WHERE i.id = stale.id AND i.state = 'executing';
