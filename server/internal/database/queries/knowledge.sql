-- name: CreateKnowledgeCollection :one
INSERT INTO knowledge_collections (organization_id, name)
VALUES (sqlc.arg(organization_id), sqlc.arg(name))
RETURNING *;

-- name: GetKnowledgeCollection :one
SELECT *
FROM knowledge_collections
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id);

-- name: AttachAgentKnowledge :one
WITH eligible AS (
    SELECT a.organization_id, a.id AS agent_id, k.id AS knowledge_id
    FROM agents a
    JOIN knowledge_collections k ON k.organization_id = a.organization_id
    WHERE a.id = sqlc.arg(agent_id) AND k.id = sqlc.arg(knowledge_id)
      AND a.organization_id = sqlc.arg(organization_id) AND a.deleted_at IS NULL
), attached AS (
    INSERT INTO agent_knowledge (organization_id, agent_id, knowledge_id)
    SELECT organization_id, agent_id, knowledge_id FROM eligible
    ON CONFLICT (agent_id, knowledge_id) DO NOTHING
)
SELECT eligible.agent_id FROM eligible;

-- name: DetachAgentKnowledge :exec
DELETE FROM agent_knowledge
WHERE organization_id = sqlc.arg(organization_id)
  AND agent_id = sqlc.arg(agent_id) AND knowledge_id = sqlc.arg(knowledge_id);

-- name: CreateKnowledgePDF :one
WITH source AS (
    INSERT INTO knowledge_sources (id, organization_id, knowledge_id, name)
    SELECT sqlc.arg(source_id), k.organization_id, k.id, sqlc.arg(name)
    FROM knowledge_collections k
    JOIN storage_integrations s ON s.organization_id = k.organization_id
    WHERE k.id = sqlc.arg(knowledge_id) AND k.organization_id = sqlc.arg(organization_id)
      AND s.id = sqlc.arg(storage_id) AND s.status = 'active'
    RETURNING id, organization_id
)
INSERT INTO knowledge_source_revisions (id, organization_id, source_id, storage_integration_id, object_key)
SELECT sqlc.arg(revision_id), source.organization_id, source.id, sqlc.arg(storage_id), sqlc.arg(object_key)
FROM source RETURNING *;

-- name: FinishKnowledgeUpload :one
UPDATE knowledge_source_revisions
SET status = sqlc.arg(status)
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id)
  AND status = 'pending_upload'
RETURNING *;

-- name: GetKnowledgeSourceRevision :one
SELECT r.id AS revision_id, s.id AS source_id, s.name, r.status, r.created_at
FROM knowledge_sources s
JOIN knowledge_source_revisions r ON r.source_id = s.id AND r.organization_id = s.organization_id
WHERE s.id = sqlc.arg(source_id)
  AND s.knowledge_id = sqlc.arg(knowledge_id) AND s.organization_id = sqlc.arg(organization_id)
ORDER BY r.created_at DESC, r.id DESC
LIMIT 1;
