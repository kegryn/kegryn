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
WITH finished AS (
    UPDATE knowledge_source_revisions AS revision
    SET status = sqlc.arg(status)
    WHERE revision.id = sqlc.arg(id) AND revision.organization_id = sqlc.arg(organization_id)
      AND revision.status = 'pending_upload'
    RETURNING revision.*
), abandon AS (
    UPDATE knowledge_sources s
    SET deleted_at = now(), cleanup_after = now()
    FROM finished f
    WHERE f.status = 'failed' AND s.id = f.source_id AND s.organization_id = f.organization_id
      AND s.deleted_at IS NULL AND s.active_revision_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM knowledge_source_revisions r WHERE r.source_id = s.id AND r.id <> f.id)
), queued AS (
    INSERT INTO outbox_events (subject, aggregate_type, aggregate_id, payload)
    SELECT 'kegryn.job.knowledge.index', 'knowledge_revision', finished.id,
           jsonb_build_object('revision_id', finished.id)
    FROM finished
    WHERE finished.status = 'uploaded'
)
SELECT * FROM finished;

-- name: GetKnowledgeSourceRevision :one
SELECT r.id AS revision_id, s.id AS source_id, s.name, r.status, r.created_at
FROM knowledge_sources s
JOIN knowledge_source_revisions r ON r.source_id = s.id AND r.organization_id = s.organization_id
WHERE s.id = sqlc.arg(source_id) AND s.deleted_at IS NULL
  AND s.knowledge_id = sqlc.arg(knowledge_id) AND s.organization_id = sqlc.arg(organization_id)
ORDER BY r.created_at DESC, r.id DESC
LIMIT 1;

-- name: ClaimKnowledgeIndex :one
WITH eligible AS (
    SELECT s.id, s.organization_id, s.knowledge_id
    FROM knowledge_sources s
    JOIN knowledge_source_revisions r ON r.source_id = s.id AND r.organization_id = s.organization_id
    WHERE r.id = sqlc.arg(revision_id) AND s.deleted_at IS NULL
      AND (r.status = 'uploaded' OR (r.status = 'indexing' AND r.index_started_at <= now() - interval '2 minutes'))
    FOR SHARE OF s
)
UPDATE knowledge_source_revisions AS r
SET status = 'indexing', index_attempt_id = sqlc.arg(attempt_id)::uuid, index_started_at = now()
FROM eligible AS s
WHERE r.id = sqlc.arg(revision_id) AND s.id = r.source_id AND s.organization_id = r.organization_id
  AND (r.status = 'uploaded' OR (r.status = 'indexing' AND r.index_started_at <= now() - interval '2 minutes'))
RETURNING r.organization_id, s.knowledge_id, r.source_id, r.storage_integration_id, r.object_key;

-- name: GetKnowledgeIndexStatus :one
SELECT CASE WHEN s.deleted_at IS NULL THEN r.status ELSE 'failed' END AS status
FROM knowledge_source_revisions r
JOIN knowledge_sources s ON s.id = r.source_id AND s.organization_id = r.organization_id
WHERE r.id = sqlc.arg(revision_id);

-- name: FinishKnowledgeIndex :one
WITH finished AS (
    UPDATE knowledge_source_revisions AS revision
    SET status = sqlc.arg(status), index_attempt_id = NULL, index_started_at = NULL,
        embedding_model = CASE WHEN sqlc.arg(status)::text = 'ready' THEN sqlc.arg(embedding_model)::text END,
        embedding_revision = CASE WHEN sqlc.arg(status)::text = 'ready' THEN sqlc.arg(embedding_revision)::text END,
        embedding_dimensions = CASE WHEN sqlc.arg(status)::text = 'ready' THEN sqlc.arg(embedding_dimensions)::integer END
    WHERE revision.id = sqlc.arg(revision_id) AND revision.status = 'indexing'
      AND revision.index_attempt_id = sqlc.arg(attempt_id)::uuid
    RETURNING revision.id, revision.source_id, revision.organization_id, revision.status, revision.created_at
), activated AS (
    UPDATE knowledge_sources AS s
    SET active_revision_id = f.id
    FROM finished f
    WHERE f.status = 'ready' AND s.deleted_at IS NULL AND s.id = f.source_id AND s.organization_id = f.organization_id
      AND NOT EXISTS (
          SELECT 1 FROM knowledge_source_revisions current
          WHERE current.id = s.active_revision_id
            AND (current.created_at, current.id) > (f.created_at, f.id)
      )
)
SELECT finished.id FROM finished;

-- name: LiveKnowledgeRevisions :many
SELECT session.organization_id, source.active_revision_id
FROM runtime_sessions session
JOIN runtime_instances worker ON worker.id = session.runtime_instance_id
JOIN agents agent ON agent.id = session.agent_id AND agent.organization_id = session.organization_id
JOIN calls call ON call.id = session.call_id AND call.organization_id = session.organization_id
LEFT JOIN agent_knowledge attachment
  ON attachment.agent_id = agent.id AND attachment.organization_id = session.organization_id
LEFT JOIN knowledge_sources source
  ON source.knowledge_id = attachment.knowledge_id AND source.organization_id = attachment.organization_id
 AND source.deleted_at IS NULL
 AND EXISTS (
     SELECT 1 FROM knowledge_source_revisions revision
     WHERE revision.id = source.active_revision_id AND revision.status = 'ready'
       AND revision.embedding_model = sqlc.arg(embedding_model)::text
       AND revision.embedding_revision = sqlc.arg(embedding_revision)::text
       AND revision.embedding_dimensions = sqlc.arg(embedding_dimensions)::integer
 )
WHERE session.id = sqlc.arg(session_id)
  AND session.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND session.generation = sqlc.arg(session_generation)
  AND session.state = 'active' AND session.allow_knowledge_search
  AND session.updated_at > statement_timestamp() - interval '30 seconds'
  AND call.state IN ('answered', 'active') AND call.ended_at IS NULL
  AND (session.id <> call.id OR call.updated_at > statement_timestamp() - interval '20 seconds')
  AND traffic_live(session.organization_id, session.call_id)
  AND agent.status = 'active' AND agent.deleted_at IS NULL
  AND worker.status IN ('registered', 'draining');

-- name: DeleteKnowledgeSource :exec
UPDATE knowledge_sources
SET deleted_at = now(), cleanup_after = now(), active_revision_id = NULL
WHERE id = sqlc.arg(source_id) AND organization_id = sqlc.arg(organization_id)
  AND knowledge_id = sqlc.arg(knowledge_id) AND deleted_at IS NULL;

-- name: ClaimKnowledgeCleanup :one
WITH candidate AS (
    SELECT s.id
    FROM knowledge_sources s
    WHERE s.deleted_at IS NOT NULL AND s.cleanup_after <= now()
      AND NOT EXISTS (
          SELECT 1 FROM knowledge_source_revisions r
          WHERE r.source_id = s.id AND r.organization_id = s.organization_id
            AND (
                (r.status = 'pending_upload' AND r.created_at > now() - interval '3 minutes')
                OR (r.status = 'indexing' AND r.index_started_at > now() - interval '2 minutes')
            )
      )
    ORDER BY s.cleanup_after, s.id
    LIMIT 1
    FOR UPDATE OF s SKIP LOCKED
)
UPDATE knowledge_sources AS s
SET cleanup_after = now() + interval '2 minutes'
FROM candidate
WHERE s.id = candidate.id
RETURNING s.id, s.organization_id, s.knowledge_id;

-- name: ListKnowledgeCleanupRevisions :many
SELECT r.id, r.storage_integration_id, r.object_key
FROM knowledge_source_revisions r
JOIN knowledge_sources s ON s.id = r.source_id AND s.organization_id = r.organization_id
WHERE r.source_id = sqlc.arg(source_id) AND r.organization_id = sqlc.arg(organization_id)
  AND s.deleted_at IS NOT NULL
ORDER BY r.id;

-- name: FinishKnowledgeCleanupRevision :exec
DELETE FROM knowledge_source_revisions r
USING knowledge_sources s
WHERE r.id = sqlc.arg(revision_id) AND r.source_id = s.id AND r.organization_id = s.organization_id
  AND s.id = sqlc.arg(source_id) AND s.organization_id = sqlc.arg(organization_id) AND s.deleted_at IS NOT NULL;

-- name: FinishKnowledgeCleanup :exec
DELETE FROM knowledge_sources s
WHERE s.id = sqlc.arg(source_id) AND s.organization_id = sqlc.arg(organization_id) AND s.deleted_at IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM knowledge_source_revisions r WHERE r.source_id = s.id AND r.organization_id = s.organization_id
  );

-- name: AbandonStaleKnowledgeUploads :execrows
WITH candidates AS (
    SELECT r.id
    FROM knowledge_source_revisions r
    JOIN knowledge_sources s ON s.id = r.source_id AND s.organization_id = r.organization_id
    WHERE r.status = 'pending_upload' AND r.created_at <= now() - interval '3 minutes'
      AND s.deleted_at IS NULL AND s.active_revision_id IS NULL
      AND NOT EXISTS (
          SELECT 1 FROM knowledge_source_revisions other WHERE other.source_id = s.id AND other.id <> r.id
      )
    ORDER BY r.created_at, r.id
    LIMIT 100
    FOR UPDATE OF r SKIP LOCKED
), stalled AS (
    UPDATE knowledge_source_revisions r
    SET status = 'failed'
    FROM candidates c
    WHERE r.id = c.id AND r.status = 'pending_upload'
    RETURNING r.source_id, r.organization_id
)
UPDATE knowledge_sources s
SET deleted_at = now(), cleanup_after = now()
FROM stalled r
WHERE s.id = r.source_id AND s.organization_id = r.organization_id AND s.deleted_at IS NULL;

-- name: ListKnowledgeCollections :many
SELECT *
FROM knowledge_collections
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(fetch_limit) OFFSET sqlc.arg(page_offset);

-- name: ListKnowledgeSources :many
SELECT r.id AS revision_id, s.id AS source_id, s.name, r.status, r.created_at
FROM knowledge_sources s
JOIN LATERAL (
    SELECT revision.id, revision.status, revision.created_at
    FROM knowledge_source_revisions revision
    WHERE revision.source_id = s.id AND revision.organization_id = s.organization_id
    ORDER BY revision.created_at DESC, revision.id DESC
    LIMIT 1
) r ON true
WHERE s.organization_id = sqlc.arg(organization_id)
  AND s.knowledge_id = sqlc.arg(knowledge_id) AND s.deleted_at IS NULL
ORDER BY s.created_at DESC, s.id DESC
LIMIT sqlc.arg(fetch_limit) OFFSET sqlc.arg(page_offset);

-- name: ListKnowledgeAgents :many
SELECT a.id AS agent_id, a.name
FROM agent_knowledge attachment
JOIN agents a ON a.id = attachment.agent_id AND a.organization_id = attachment.organization_id
WHERE attachment.organization_id = sqlc.arg(organization_id)
  AND attachment.knowledge_id = sqlc.arg(knowledge_id) AND a.deleted_at IS NULL
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(fetch_limit) OFFSET sqlc.arg(page_offset);
