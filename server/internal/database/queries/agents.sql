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
    sqlc.arg(version),
    sqlc.arg(instructions),
    sqlc.arg(model_configuration)
FROM agents AS a
WHERE a.organization_id = sqlc.arg(organization_id)
  AND a.id = sqlc.arg(agent_id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
RETURNING *;

-- name: GetAgentVersion :one
SELECT v.*
FROM agent_versions AS v
JOIN agents AS a
  ON a.id = v.agent_id
 AND a.organization_id = v.organization_id
WHERE v.organization_id = sqlc.arg(organization_id)
  AND v.id = sqlc.arg(id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
LIMIT 1;
