CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,

    CONSTRAINT uq_agents_id_organization UNIQUE (id, organization_id),
    CONSTRAINT chk_agents_name CHECK (length(trim(name)) > 0),
    CONSTRAINT chk_agents_status CHECK (status IN ('active', 'disabled'))
);

CREATE INDEX IF NOT EXISTS idx_agents_organization_created
    ON agents (organization_id, created_at DESC);

CREATE TRIGGER set_agents_updated_at
BEFORE UPDATE ON agents
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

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

-- Each DID must be explicitly pinned before it can accept voice traffic.
CREATE TABLE IF NOT EXISTS agent_bindings (
    phone_number_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    FOREIGN KEY (phone_number_id, organization_id)
        REFERENCES phone_numbers(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (agent_version_id, organization_id)
        REFERENCES agent_versions(id, organization_id) ON DELETE RESTRICT
);

CREATE OR REPLACE FUNCTION reject_agent_version_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'agent versions are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER reject_agent_version_mutation
BEFORE UPDATE OR DELETE ON agent_versions
FOR EACH ROW
EXECUTE FUNCTION reject_agent_version_mutation();
