-- name: AuthorizeToolInvocation :one
INSERT INTO tool_invocations (
    organization_id, session_id, agent_id, tool_id,
    operation, task_id, session_generation, arguments_digest,
    state, authorized_at, expires_at
)
SELECT t.organization_id, t.session_id, t.agent_id, t.tool_id,
       t.operation, sqlc.arg(task_id), t.generation, sqlc.arg(arguments_digest),
       'authorized', statement_timestamp(), statement_timestamp() + interval '10 seconds'
FROM live_call_tools t
WHERE t.session_id = sqlc.arg(session_id)
  AND t.organization_id = sqlc.arg(organization_id)
  AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND t.call_id = sqlc.arg(call_id)
  AND t.agent_id = sqlc.arg(agent_id)
  AND t.generation = sqlc.arg(session_generation)
  AND EXISTS (
      SELECT 1 FROM billing_reservations r
      WHERE r.organization_id = t.organization_id AND r.call_id = t.call_id
        AND r.expires_at > statement_timestamp()
  )
  AND t.name = sqlc.arg(tool_name)
  AND t.operation = sqlc.arg(operation)
  AND (sqlc.arg(allow_custom_policy)::boolean OR NOT EXISTS (
      SELECT 1 FROM agent_tools AS policy
      WHERE policy.organization_id = t.organization_id AND policy.agent_id = t.agent_id
        AND policy.tool_id = t.tool_id AND policy.operation = t.operation
        AND policy.configuration ? 'token_policy'
  ))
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
      AND t.agent_id = sqlc.arg(agent_id)
      AND t.generation = sqlc.arg(session_generation)
    FOR SHARE OF t
)
UPDATE tool_invocations AS i
SET state = 'succeeded',
    consumed_at = statement_timestamp(),
    completed_at = statement_timestamp()
FROM live
WHERE i.id = sqlc.arg(id)
  AND i.session_id = live.session_id
  AND i.organization_id = live.organization_id
  AND i.agent_id = live.agent_id
  AND i.tool_id = live.tool_id
  AND i.operation = live.operation
  AND i.session_generation = live.generation
  AND i.task_id = sqlc.arg(task_id)
  AND i.arguments_digest = sqlc.arg(arguments_digest)
  AND i.state = 'authorized'
  AND i.expires_at > clock_timestamp()
RETURNING live.call_state;
