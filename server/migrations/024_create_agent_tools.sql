CREATE TABLE IF NOT EXISTS agent_tools (
    organization_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    operation TEXT NOT NULL,
    input_schema JSONB NOT NULL,
    configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT pk_agent_tools PRIMARY KEY (agent_version_id, tool_id, operation),
    CONSTRAINT uq_agent_tools_binding_scope UNIQUE (agent_version_id, tool_id, operation, organization_id),
    CONSTRAINT fk_agent_tools_agent_version_scope
        FOREIGN KEY (agent_version_id, organization_id)
        REFERENCES agent_versions(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_agent_tools_tool_scope
        FOREIGN KEY (tool_id, organization_id)
        REFERENCES tools(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_agent_tools_operation CHECK (length(trim(operation)) > 0),
    CONSTRAINT chk_agent_tools_input_schema CHECK (jsonb_typeof(input_schema) = 'object'),
    CONSTRAINT chk_agent_tools_configuration CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_agent_tools_tool
    ON agent_tools (tool_id, organization_id);
