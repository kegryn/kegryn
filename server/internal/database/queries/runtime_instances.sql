-- name: ListPlacementCandidates :many
SELECT *
FROM runtime_instances
WHERE status = 'registered'
ORDER BY id;

-- name: GetRuntimeInstance :one
SELECT *
FROM runtime_instances
WHERE id = sqlc.arg(id)
LIMIT 1;
