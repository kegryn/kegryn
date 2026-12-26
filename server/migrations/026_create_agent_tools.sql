CREATE TABLE IF NOT EXISTS tool_definitions (
    name TEXT PRIMARY KEY CHECK (name ~ '^[a-z][a-z0-9_]{0,63}$')
);

CREATE TABLE IF NOT EXISTS tool_versions (
    name TEXT NOT NULL REFERENCES tool_definitions(name),
    version INTEGER NOT NULL CHECK (version > 0),
    operation TEXT NOT NULL CHECK (operation IN ('read', 'write')),
    description TEXT NOT NULL,
    input_schema JSONB NOT NULL CHECK (jsonb_typeof(input_schema) = 'object'),
    output_schema JSONB NOT NULL CHECK (jsonb_typeof(output_schema) = 'object'),
    executor_kind TEXT NOT NULL CHECK (length(btrim(executor_kind)) > 0),
    PRIMARY KEY (name, version),
    UNIQUE (name, version, operation)
);

CREATE FUNCTION reject_tool_version_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'tool versions are immutable';
END;
$$;

CREATE TRIGGER enforce_immutable_tool_version
BEFORE UPDATE OR DELETE ON tool_versions
FOR EACH ROW EXECUTE FUNCTION reject_tool_version_change();

INSERT INTO tool_definitions (name) VALUES ('call_status'), ('search_knowledge');
INSERT INTO tool_versions (name, version, operation, description, input_schema, output_schema, executor_kind)
VALUES (
    'call_status', 1, 'read', 'Read current call state',
    '{"type":"object","properties":{},"additionalProperties":false}',
    '{"type":"object","properties":{"state":{"type":"string","description":"Current call state","maxLength":32}},"required":["state"],"additionalProperties":false}',
    'call_status'
), (
    'search_knowledge', 1, 'read', 'Find excerpts in attached Knowledge',
    '{"type":"object","properties":{"query":{"type":"string","description":"Search query","minLength":1,"maxLength":1000}},"required":["query"],"additionalProperties":false}',
    '{"type":"object","properties":{"excerpts":{"type":"array","description":"Matching excerpts","maxItems":3,"items":{"type":"object","properties":{"source_id":{"type":"string","description":"Source identifier","minLength":36,"maxLength":36},"text":{"type":"string","description":"Excerpt text","maxLength":1400}},"required":["source_id","text"],"additionalProperties":false}}},"required":["excerpts"],"additionalProperties":false}',
    'search_knowledge'
);

CREATE TABLE IF NOT EXISTS agent_tools (
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    tool_id UUID NOT NULL DEFAULT gen_random_uuid(),
    operation TEXT NOT NULL,
    tool_version INTEGER NOT NULL,
    configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,

    CONSTRAINT pk_agent_tools PRIMARY KEY (agent_id, tool_id, operation),
    CONSTRAINT uq_agent_tools_binding_scope UNIQUE (agent_id, tool_id, operation, organization_id, name, tool_version),
    FOREIGN KEY (name, tool_version, operation) REFERENCES tool_versions(name, version, operation),
    CONSTRAINT fk_agent_tools_agent_scope
        FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_agent_tools_name CHECK (length(trim(name)) > 0),
    CONSTRAINT chk_agent_tools_status CHECK (status IN ('active', 'disabled')),
    CONSTRAINT chk_agent_tools_operation CHECK (length(trim(operation)) > 0),
    CONSTRAINT chk_agent_tools_configuration CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_agent_tools_tool
    ON agent_tools (tool_id, organization_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_tools_active_name
    ON agent_tools (agent_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL;
