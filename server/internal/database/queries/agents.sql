-- name: CreateAgent :one
INSERT INTO agents (organization_id, name)
VALUES (sqlc.arg(organization_id), sqlc.arg(name))
RETURNING *;

-- name: GetAgent :one
SELECT *
FROM agents
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND deleted_at IS NULL
LIMIT 1;

-- name: CreateAgentVersion :one
INSERT INTO agent_versions (
    organization_id,
    agent_id,
    version,
    instructions,
    model_configuration
)
SELECT
    a.organization_id,
    a.id,
    (SELECT COALESCE(MAX(v.version), 0) + 1 FROM agent_versions v WHERE v.agent_id = a.id),
    sqlc.arg(instructions),
    '{}'::jsonb
FROM agents AS a
WHERE a.organization_id = sqlc.arg(organization_id)
  AND a.id = sqlc.arg(agent_id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
RETURNING *;

-- name: GetAgentVersion :one
SELECT v.*
FROM configured_agent_versions AS v
JOIN agents AS a
  ON a.id = v.agent_id
 AND a.organization_id = v.organization_id
WHERE v.organization_id = sqlc.arg(organization_id)
  AND v.id = sqlc.arg(id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
LIMIT 1;

-- name: ListAgents :many
SELECT *
FROM agents
WHERE organization_id = $1
  AND deleted_at IS NULL
ORDER BY created_at DESC, id;

-- name: UpdateAgent :one
UPDATE agents
SET
    name = COALESCE(sqlc.narg(name), name),
    status = COALESCE(sqlc.narg(status), status)
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND deleted_at IS NULL
RETURNING *;

-- name: ArchiveAgent :one
UPDATE agents
SET
    status = 'disabled',
    deleted_at = now()
WHERE organization_id = $1
  AND id = $2
  AND deleted_at IS NULL
RETURNING id;

-- name: LockAgentForPublish :one
SELECT id
FROM agents
WHERE organization_id = $1
  AND id = $2
  AND status = 'active'
  AND deleted_at IS NULL
FOR UPDATE;

-- name: ListAgentVersions :many
SELECT *
FROM configured_agent_versions
WHERE organization_id = $1
  AND agent_id = $2
ORDER BY version DESC;
