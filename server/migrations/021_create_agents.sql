CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    instructions TEXT NOT NULL CHECK (length(btrim(instructions)) > 0),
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

-- Each inbound number routes to one agent in its own organization.
CREATE TABLE IF NOT EXISTS agent_bindings (
    phone_number_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    FOREIGN KEY (phone_number_id, organization_id)
        REFERENCES phone_numbers(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id) ON DELETE RESTRICT
);
