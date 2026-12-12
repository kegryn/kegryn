-- name: CreateAgent :one
INSERT INTO agents (organization_id, name, instructions, status)
VALUES (sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(instructions), COALESCE(sqlc.narg(status)::text, 'active'))
RETURNING *;

-- name: GetAgent :one
SELECT *
FROM configured_agents
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND deleted_at IS NULL
LIMIT 1;

-- name: ListAgents :many
SELECT *
FROM configured_agents
WHERE organization_id = $1
  AND deleted_at IS NULL
ORDER BY created_at DESC, id;

-- name: UpdateAgent :one
UPDATE agents
SET
    name = COALESCE(sqlc.narg(name), name),
    instructions = COALESCE(sqlc.narg(instructions), instructions),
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
