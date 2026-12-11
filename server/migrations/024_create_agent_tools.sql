CREATE TABLE agent_tools (
    organization_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    operation TEXT NOT NULL CHECK (length(trim(operation)) > 0),
    input_schema JSONB NOT NULL CHECK (jsonb_typeof(input_schema) = 'object'),
    configuration JSONB NOT NULL CHECK (jsonb_typeof(configuration) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_version_id, tool_id, operation),
    UNIQUE (agent_version_id, tool_id, operation, organization_id),
    FOREIGN KEY (agent_version_id, organization_id) REFERENCES agent_versions(id, organization_id) ON DELETE RESTRICT,
    FOREIGN KEY (tool_id, organization_id) REFERENCES tools(id, organization_id) ON DELETE RESTRICT
);

CREATE INDEX idx_agent_tools_tool ON agent_tools (tool_id, organization_id);
