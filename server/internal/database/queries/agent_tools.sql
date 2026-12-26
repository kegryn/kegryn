-- name: GetAgentToolPermission :one
SELECT a.allow_call_status,
       COALESCE((t.configuration #>> '{token_policy,ttl_seconds}')::int, 0)::int AS ttl_seconds
FROM configured_agents AS a
LEFT JOIN agent_tools AS t
    ON t.organization_id = a.organization_id AND t.agent_id = a.id
    AND t.name = 'call_status' AND t.operation = 'read'
    AND t.status = 'active' AND t.deleted_at IS NULL
WHERE a.organization_id = sqlc.arg(organization_id)
    AND a.id = sqlc.arg(id)
    AND a.deleted_at IS NULL;

-- name: LockToolAgent :one
SELECT id
FROM agents
WHERE organization_id = sqlc.arg(organization_id)
    AND id = sqlc.arg(id)
    AND deleted_at IS NULL
FOR UPDATE;

-- name: EnableCallStatus :exec
INSERT INTO agent_tools (
    organization_id, agent_id, definition_id, tool_scope_id, name, operation, tool_version, configuration
)
SELECT sqlc.arg(organization_id)::uuid, sqlc.arg(agent_id)::uuid, t.id, t.scope_id, t.name, 'read', 1,
    CASE WHEN sqlc.arg(ttl_seconds)::int = 0 THEN '{}'::jsonb
         ELSE jsonb_build_object('token_policy', jsonb_build_object('ttl_seconds', sqlc.arg(ttl_seconds)::int))
    END
FROM tools t WHERE t.organization_id IS NULL AND t.name = 'call_status'
ON CONFLICT (agent_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL
DO UPDATE SET configuration = (agent_tools.configuration - 'token_policy') || EXCLUDED.configuration
WHERE agent_tools.organization_id = EXCLUDED.organization_id;

-- name: DisableCallStatus :exec
UPDATE agent_tools
SET status = 'disabled', deleted_at = statement_timestamp()
WHERE organization_id = sqlc.arg(organization_id)
    AND agent_id = sqlc.arg(agent_id)
    AND name = 'call_status' AND operation = 'read'
    AND status = 'active' AND deleted_at IS NULL;

-- name: ListBuiltinToolVersions :many
SELECT v.name, v.version, v.executor_kind, v.input_schema, v.output_schema
FROM tool_versions v JOIN tools t ON t.id = v.tool_id
WHERE t.organization_id IS NULL AND v.name IN ('call_status', 'search_knowledge') AND version = 1 AND operation = 'read';
