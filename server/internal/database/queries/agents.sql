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
WHERE organization_id = sqlc.arg(organization_id)
  AND deleted_at IS NULL
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at < sqlc.narg(date_to))
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name::text), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:asc' THEN created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:desc' THEN created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:asc' THEN name END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:desc' THEN name END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:asc' THEN status END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status:desc' THEN status END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'updated_at:asc' THEN updated_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'updated_at:desc' THEN updated_at END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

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
