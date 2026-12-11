CREATE TABLE IF NOT EXISTS agent_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    version INTEGER NOT NULL,
    instructions TEXT NOT NULL,
    model_configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_agent_versions_id_organization UNIQUE (id, organization_id),
    CONSTRAINT uq_agent_versions_agent_version UNIQUE (agent_id, version),
    CONSTRAINT fk_agent_versions_agent_scope
        FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_agent_versions_model_configuration CHECK (jsonb_typeof(model_configuration) = 'object'),
    CONSTRAINT chk_agent_versions_version_positive CHECK (version > 0)
);
