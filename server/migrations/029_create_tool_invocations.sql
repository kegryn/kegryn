CREATE TABLE IF NOT EXISTS tool_invocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    session_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    tool_id UUID NOT NULL,
    tool_version INTEGER NOT NULL,
    tool_name TEXT NOT NULL,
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
        FOREIGN KEY (session_id, organization_id, agent_id)
        REFERENCES runtime_sessions(id, organization_id, agent_id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_tool_invocations_binding_scope
        FOREIGN KEY (session_id, organization_id, agent_id, tool_id, operation, tool_version, tool_name)
        REFERENCES runtime_session_tools(session_id, organization_id, agent_id, tool_id, operation, tool_version, name)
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

-- Both authorization and execution require the same live assignment and
-- original permission. A replacement permission applies only to new sessions.
CREATE VIEW live_call_tools AS
SELECT s.id AS session_id, s.organization_id, s.agent_id, s.call_id,
       s.runtime_instance_id, s.generation, b.tool_id, t.name, t.operation, t.tool_version,
       c.state AS call_state,
       b.configuration ? 'token_policy' AS custom_policy,
       CASE WHEN NOT (b.configuration ? 'token_policy') THEN 10
            WHEN b.configuration #>> '{token_policy,ttl_seconds}' ~ '^[1-9]$'
                THEN (b.configuration #>> '{token_policy,ttl_seconds}')::int
       END AS ttl_seconds
FROM runtime_sessions s
JOIN calls c ON c.id = s.call_id AND c.organization_id = s.organization_id
JOIN agents a ON a.id = s.agent_id AND a.organization_id = s.organization_id
JOIN runtime_instances w ON w.id = s.runtime_instance_id
JOIN runtime_session_tools t
  ON t.session_id = s.id AND t.organization_id = s.organization_id AND t.agent_id = s.agent_id
JOIN agent_tools b
  ON b.agent_id = s.agent_id AND b.organization_id = s.organization_id
 AND b.tool_id = t.tool_id AND b.operation = t.operation
 AND b.name = t.name AND b.tool_version = t.tool_version
WHERE s.state = 'active'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.state IN ('answered', 'active') AND c.ended_at IS NULL
  AND (s.id <> c.id OR c.updated_at > statement_timestamp() - interval '20 seconds')
  AND a.status = 'active' AND a.deleted_at IS NULL
  AND w.status IN ('registered', 'draining')
  AND b.status = 'active' AND b.deleted_at IS NULL
  AND b.operation = 'read' AND t.tool_version = 1
  AND (b.name = 'call_status' OR (b.name = 'search_knowledge' AND s.allow_knowledge_search));
