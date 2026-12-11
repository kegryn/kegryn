CREATE TABLE IF NOT EXISTS tool_invocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    session_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    operation TEXT NOT NULL,
    task_id TEXT NOT NULL,
    session_generation BIGINT NOT NULL,
    arguments_digest BYTEA NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending',
    authorized_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    consumed_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_tool_invocations_session_task UNIQUE (session_id, task_id),
    CONSTRAINT fk_tool_invocations_session_scope
        FOREIGN KEY (session_id, organization_id, agent_version_id)
        REFERENCES runtime_sessions(id, organization_id, agent_version_id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_tool_invocations_binding_scope
        FOREIGN KEY (agent_version_id, tool_id, operation, organization_id)
        REFERENCES agent_tools(agent_version_id, tool_id, operation, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_tool_invocations_authorization_timestamps CHECK ((authorized_at IS NULL) = (expires_at IS NULL)),
    CONSTRAINT chk_tool_invocations_expiry CHECK (expires_at IS NULL OR expires_at > authorized_at),
    CONSTRAINT chk_tool_invocations_consumption CHECK (
        consumed_at IS NULL OR (
            authorized_at IS NOT NULL
            AND consumed_at >= authorized_at
            AND consumed_at < expires_at
        )
    ),
    CONSTRAINT chk_tool_invocations_authorized_state CHECK (
        state NOT IN ('authorized', 'executing', 'succeeded', 'failed', 'expired') OR authorized_at IS NOT NULL
    ),
    CONSTRAINT chk_tool_invocations_consumed_state CHECK (
        state NOT IN ('executing', 'succeeded', 'failed') OR consumed_at IS NOT NULL
    ),
    CONSTRAINT chk_tool_invocations_terminal_timestamp CHECK (
        (state IN ('denied', 'succeeded', 'failed', 'expired')) = (completed_at IS NOT NULL)
    ),
    CONSTRAINT chk_tool_invocations_task_id CHECK (length(trim(task_id)) > 0),
    CONSTRAINT chk_tool_invocations_session_generation CHECK (session_generation > 0),
    CONSTRAINT chk_tool_invocations_arguments_digest CHECK (octet_length(arguments_digest) = 32),
    CONSTRAINT chk_tool_invocations_state CHECK (
        state IN ('pending', 'denied', 'authorized', 'executing', 'succeeded', 'failed', 'expired')
    )
);

CREATE INDEX IF NOT EXISTS idx_tool_invocations_organization_created
    ON tool_invocations (organization_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_tool_invocations_expiry
    ON tool_invocations (expires_at)
    WHERE state = 'authorized';

CREATE TRIGGER set_tool_invocations_updated_at
BEFORE UPDATE ON tool_invocations
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
