CREATE TABLE IF NOT EXISTS knowledge_collections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, organization_id),
    UNIQUE (organization_id, name)
);

CREATE TABLE IF NOT EXISTS knowledge_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    knowledge_id UUID NOT NULL,
    name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 255),
    active_revision_id UUID,
    deleted_at TIMESTAMPTZ,
    cleanup_after TIMESTAMPTZ,
    CHECK ((deleted_at IS NULL) = (cleanup_after IS NULL)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, organization_id),
    FOREIGN KEY (knowledge_id, organization_id)
        REFERENCES knowledge_collections(id, organization_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_knowledge_sources_collection ON knowledge_sources (knowledge_id);

CREATE INDEX IF NOT EXISTS idx_knowledge_sources_cleanup ON knowledge_sources (cleanup_after)
    WHERE deleted_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS knowledge_source_revisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    source_id UUID NOT NULL,
    storage_integration_id UUID NOT NULL,
    object_key TEXT NOT NULL CHECK (object_key LIKE 'kegryn/knowledge/%'),
    status TEXT NOT NULL DEFAULT 'pending_upload'
        CHECK (status IN ('pending_upload', 'uploaded', 'indexing', 'ready', 'failed')),
    index_attempt_id UUID,
    index_started_at TIMESTAMPTZ,
    embedding_model TEXT,
    embedding_revision TEXT,
    embedding_dimensions INTEGER CHECK (embedding_dimensions > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'indexing') = (index_attempt_id IS NOT NULL)),
    CHECK ((status = 'indexing') = (index_started_at IS NOT NULL)),
    CHECK ((status = 'ready') = (embedding_model IS NOT NULL)),
    CHECK ((status = 'ready') = (embedding_revision IS NOT NULL)),
    CHECK ((status = 'ready') = (embedding_dimensions IS NOT NULL)),
    UNIQUE (id, source_id, organization_id),
    UNIQUE (storage_integration_id, object_key),
    FOREIGN KEY (source_id, organization_id)
        REFERENCES knowledge_sources(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (storage_integration_id, organization_id)
        REFERENCES storage_integrations(id, organization_id) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE knowledge_sources ADD CONSTRAINT fk_knowledge_source_active_revision
    FOREIGN KEY (active_revision_id, id, organization_id)
    REFERENCES knowledge_source_revisions(id, source_id, organization_id);

CREATE INDEX IF NOT EXISTS idx_knowledge_revisions_source ON knowledge_source_revisions (source_id);

CREATE TABLE IF NOT EXISTS agent_knowledge (
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    knowledge_id UUID NOT NULL,
    PRIMARY KEY (agent_id, knowledge_id),
    FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (knowledge_id, organization_id)
        REFERENCES knowledge_collections(id, organization_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_agent_knowledge_collection ON agent_knowledge (knowledge_id);

CREATE INDEX IF NOT EXISTS idx_knowledge_pending_uploads
    ON knowledge_source_revisions (created_at, id)
    WHERE status = 'pending_upload';

CREATE INDEX IF NOT EXISTS idx_knowledge_collection_list
    ON knowledge_collections (organization_id, created_at DESC, id DESC);
