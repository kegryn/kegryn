CREATE TABLE tool_invocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    session_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    operation TEXT NOT NULL,
    task_id TEXT NOT NULL CHECK (length(trim(task_id)) > 0),
    session_generation BIGINT NOT NULL CHECK (session_generation > 0),
    arguments_digest BYTEA NOT NULL CHECK (octet_length(arguments_digest) = 32),
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'denied', 'authorized', 'executing', 'succeeded', 'failed', 'expired')),
    authorized_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    consumed_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, task_id),
    FOREIGN KEY (session_id, organization_id, agent_version_id) REFERENCES runtime_sessions(id, organization_id, agent_version_id) ON DELETE RESTRICT,
    FOREIGN KEY (agent_version_id, tool_id, operation, organization_id) REFERENCES agent_tools(agent_version_id, tool_id, operation, organization_id) ON DELETE RESTRICT,
    CHECK ((authorized_at IS NULL) = (expires_at IS NULL)),
    CHECK (expires_at IS NULL OR expires_at > authorized_at),
    CHECK (consumed_at IS NULL OR (authorized_at IS NOT NULL AND consumed_at >= authorized_at AND consumed_at < expires_at)),
    CHECK (state NOT IN ('authorized', 'executing', 'succeeded', 'failed', 'expired') OR authorized_at IS NOT NULL),
    CHECK (state NOT IN ('executing', 'succeeded', 'failed') OR consumed_at IS NOT NULL),
    CHECK ((state IN ('denied', 'succeeded', 'failed', 'expired')) = (completed_at IS NOT NULL))
);

CREATE INDEX idx_tool_invocations_organization_created ON tool_invocations (organization_id, created_at DESC);
CREATE INDEX idx_tool_invocations_expiry ON tool_invocations (expires_at) WHERE state = 'authorized';

CREATE TRIGGER set_tool_invocations_updated_at
BEFORE UPDATE ON tool_invocations
FOR EACH ROW EXECUTE FUNCTION set_updated_at();
