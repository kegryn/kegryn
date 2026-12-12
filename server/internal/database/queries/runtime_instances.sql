-- name: GetRuntimeInstance :one
SELECT *
FROM runtime_instances
WHERE id = sqlc.arg(id)
LIMIT 1;
