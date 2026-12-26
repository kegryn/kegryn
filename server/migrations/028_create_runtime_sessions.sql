CREATE TABLE IF NOT EXISTS runtime_instances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identity TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'registered',
    capabilities JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_runtime_instances_identity UNIQUE (identity),
    CONSTRAINT chk_runtime_instances_identity CHECK (length(trim(identity)) > 0),
    CONSTRAINT chk_runtime_instances_endpoint CHECK (length(trim(endpoint)) > 0),
    CONSTRAINT chk_runtime_instances_status CHECK (status IN ('registered', 'draining', 'disabled')),
    CONSTRAINT chk_runtime_instances_capabilities CHECK (jsonb_typeof(capabilities) = 'object')
);

CREATE TRIGGER set_runtime_instances_updated_at
BEFORE UPDATE ON runtime_instances
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS runtime_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    call_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    -- Session retries use the same prompt and credential IDs. No keys are stored here.
    instructions TEXT NOT NULL,
    model_configuration JSONB NOT NULL CHECK (jsonb_typeof(model_configuration) = 'object'),
    allow_call_status BOOLEAN NOT NULL DEFAULT false,
    allow_knowledge_search BOOLEAN NOT NULL DEFAULT false,
    runtime_instance_id UUID REFERENCES runtime_instances(id) ON DELETE RESTRICT,
    state TEXT NOT NULL DEFAULT 'pending',
    generation BIGINT NOT NULL DEFAULT 1,
    started_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_runtime_sessions_id_organization_agent UNIQUE (id, organization_id, agent_id),
    CONSTRAINT fk_runtime_sessions_call_scope
        FOREIGN KEY (call_id, organization_id)
        REFERENCES calls(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_runtime_sessions_agent_scope
        FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_runtime_sessions_assignment CHECK (
        state NOT IN ('starting', 'active', 'stopping') OR runtime_instance_id IS NOT NULL
    ),
    CONSTRAINT chk_runtime_sessions_terminal_timestamp CHECK ((state IN ('completed', 'failed', 'cancelled')) = (ended_at IS NOT NULL)),
    CONSTRAINT chk_runtime_sessions_ended_at CHECK (ended_at IS NULL OR started_at IS NULL OR ended_at >= started_at),
    CONSTRAINT chk_runtime_sessions_state CHECK (
        state IN ('pending', 'starting', 'active', 'stopping', 'completed', 'failed', 'cancelled')
    ),
    CONSTRAINT chk_runtime_sessions_generation CHECK (generation > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_runtime_sessions_live_call
    ON runtime_sessions (call_id)
    WHERE state IN ('pending', 'starting', 'active', 'stopping');

CREATE INDEX IF NOT EXISTS idx_runtime_sessions_organization_created
    ON runtime_sessions (organization_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_runtime_sessions_instance_state
    ON runtime_sessions (runtime_instance_id, state);

CREATE TRIGGER set_runtime_sessions_updated_at
BEFORE UPDATE ON runtime_sessions
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS runtime_session_tools (
    session_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    name TEXT NOT NULL,
    tool_version INTEGER NOT NULL,
    operation TEXT NOT NULL,
    PRIMARY KEY (session_id, tool_id, operation),
    UNIQUE (session_id, organization_id, agent_id, tool_id, operation, tool_version, name),
    FOREIGN KEY (session_id, organization_id, agent_id)
        REFERENCES runtime_sessions(id, organization_id, agent_id) ON DELETE RESTRICT,
    FOREIGN KEY (agent_id, tool_id, operation, organization_id, name, tool_version)
        REFERENCES agent_tools(agent_id, tool_id, operation, organization_id, name, tool_version)
        ON DELETE RESTRICT
);
