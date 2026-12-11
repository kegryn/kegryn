CREATE TABLE agent_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    instructions TEXT NOT NULL,
    model_configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, organization_id),
    UNIQUE (agent_id, version),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents(id, organization_id) ON DELETE RESTRICT,
    CHECK (jsonb_typeof(model_configuration) = 'object')
);
