-- name: AuthorizeToolInvocation :one
INSERT INTO tool_invocations (
    organization_id, session_id, agent_version_id, tool_id,
    operation, task_id, session_generation, arguments_digest,
    state, authorized_at, expires_at
)
SELECT
    s.organization_id, s.id, s.agent_version_id, b.tool_id,
    b.operation, sqlc.arg(task_id), s.generation, sqlc.arg(arguments_digest),
    'authorized', statement_timestamp(), statement_timestamp() + INTERVAL '10 seconds'
FROM runtime_sessions AS s
JOIN calls AS c
  ON c.id = s.call_id AND c.organization_id = s.organization_id
JOIN agent_tools AS b
  ON b.agent_version_id = s.agent_version_id AND b.organization_id = s.organization_id
WHERE s.id = sqlc.arg(session_id)
  AND s.call_id = sqlc.arg(call_id)
  AND s.agent_version_id = sqlc.arg(agent_version_id)
  AND s.generation = sqlc.arg(session_generation)
  AND s.state = 'active'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.ended_at IS NULL
  AND (s.id <> c.id OR c.updated_at > statement_timestamp() - interval '20 seconds')
  AND EXISTS (SELECT 1 FROM runtime_instances w WHERE w.id = s.runtime_instance_id
              AND w.status IN ('registered','draining'))
  AND c.state IN ('answered', 'active')
  AND b.status = 'active'
  AND b.deleted_at IS NULL
  AND b.name = sqlc.arg(tool_name)
  AND b.operation = sqlc.arg(operation)
ON CONFLICT (session_id, task_id) DO NOTHING
RETURNING *;

-- name: ConsumeToolInvocation :one
UPDATE tool_invocations AS i
SET
    state = 'executing',
    consumed_at = statement_timestamp()
FROM runtime_sessions AS s, calls AS c, agent_tools AS b
WHERE i.id = sqlc.arg(id)
  AND i.organization_id = sqlc.arg(organization_id)
  AND i.session_id = sqlc.arg(session_id)
  AND i.session_generation = sqlc.arg(session_generation)
  AND i.arguments_digest = sqlc.arg(arguments_digest)
  AND i.state = 'authorized'
  AND i.expires_at > statement_timestamp()
  AND s.id = i.session_id
  AND s.organization_id = i.organization_id
  AND s.generation = i.session_generation
  AND s.state = 'active'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.ended_at IS NULL
  AND (s.id <> c.id OR c.updated_at > statement_timestamp() - interval '20 seconds')
  AND EXISTS (SELECT 1 FROM runtime_instances w WHERE w.id = s.runtime_instance_id
              AND w.status IN ('registered','draining'))
  AND c.id = s.call_id
  AND c.organization_id = s.organization_id
  AND c.state IN ('answered', 'active')
  AND b.agent_version_id = i.agent_version_id
  AND b.tool_id = i.tool_id
  AND b.operation = i.operation
  AND b.organization_id = i.organization_id
  AND b.status = 'active'
  AND b.deleted_at IS NULL
  AND b.name = 'call_status' AND i.operation = 'read'
RETURNING i.*, c.state AS call_state;

-- name: CompleteToolInvocation :one
UPDATE tool_invocations
SET
    state = CASE WHEN sqlc.arg(succeeded)::boolean THEN 'succeeded' ELSE 'failed' END,
    completed_at = statement_timestamp()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND state = 'executing'
RETURNING *;
