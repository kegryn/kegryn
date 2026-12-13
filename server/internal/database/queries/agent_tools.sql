-- name: GetAgentToolPermission :one
SELECT allow_call_status
FROM configured_agents
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: LockToolAgent :one
SELECT id FROM agents
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL
FOR UPDATE;

-- name: EnableCallStatus :exec
INSERT INTO agent_tools (
    organization_id, agent_id, name, operation, description, input_schema, configuration
)
VALUES (
    $1, $2, 'call_status', 'read', 'Read current call state',
    '{"type":"object","properties":{},"additionalProperties":false}', '{}'
)
ON CONFLICT (agent_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL
DO NOTHING;

-- name: DisableCallStatus :exec
UPDATE agent_tools SET status = 'disabled', deleted_at = statement_timestamp()
WHERE organization_id = $1 AND agent_id = $2
  AND name = 'call_status' AND operation = 'read'
  AND status = 'active' AND deleted_at IS NULL;
