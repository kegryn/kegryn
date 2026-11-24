CREATE TABLE call_sessions (
    call_id UUID PRIMARY KEY,
    agent_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'ended')),
    ended_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((status = 'active' AND ended_at IS NULL) OR status = 'ended')
);

CREATE TABLE agent_tasks (
    task_id UUID PRIMARY KEY,
    call_id UUID NOT NULL REFERENCES call_sessions (call_id) ON DELETE CASCADE,
    agent_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'cancelled', 'completed', 'failed')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX agent_tasks_call_agent_idx
    ON agent_tasks (call_id, agent_id, status);

CREATE TABLE agent_tool_permissions (
    agent_id UUID NOT NULL,
    tool_name TEXT NOT NULL,
    operation TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (agent_id, tool_name, operation)
);

CREATE TABLE tool_invocation_tokens (
    token_hash BYTEA PRIMARY KEY,
    call_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    task_id UUID NOT NULL,
    tool_name TEXT NOT NULL,
    operation TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX tool_invocation_tokens_expiry_idx
    ON tool_invocation_tokens (expires_at)
    WHERE consumed_at IS NULL;