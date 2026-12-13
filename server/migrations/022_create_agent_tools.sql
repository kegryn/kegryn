CREATE TABLE IF NOT EXISTS agent_tools (
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    tool_id UUID NOT NULL DEFAULT gen_random_uuid(),
    operation TEXT NOT NULL,
    input_schema JSONB NOT NULL,
    configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,

    CONSTRAINT pk_agent_tools PRIMARY KEY (agent_id, tool_id, operation),
    CONSTRAINT uq_agent_tools_binding_scope UNIQUE (agent_id, tool_id, operation, organization_id),
    CONSTRAINT fk_agent_tools_agent_scope
        FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_agent_tools_name CHECK (length(trim(name)) > 0),
    CONSTRAINT chk_agent_tools_status CHECK (status IN ('active', 'disabled')),
    CONSTRAINT chk_agent_tools_operation CHECK (length(trim(operation)) > 0),
    CONSTRAINT chk_agent_tools_input_schema CHECK (jsonb_typeof(input_schema) = 'object'),
    CONSTRAINT chk_agent_tools_configuration CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_agent_tools_tool
    ON agent_tools (tool_id, organization_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_tools_active_name
    ON agent_tools (agent_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL;
