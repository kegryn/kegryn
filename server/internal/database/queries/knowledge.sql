-- name: CreateKnowledgeCollection :one
INSERT INTO knowledge_collections (organization_id, name)
VALUES (sqlc.arg(organization_id), sqlc.arg(name))
RETURNING *;

-- name: GetKnowledgeCollection :one
SELECT *
FROM knowledge_collections
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id);
