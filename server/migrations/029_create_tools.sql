CREATE TABLE IF NOT EXISTS tools (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID REFERENCES organizations(id) ON DELETE RESTRICT,
    scope_id UUID GENERATED ALWAYS AS (
        COALESCE(organization_id, '00000000-0000-0000-0000-000000000000'::uuid)
    ) STORED,
    name TEXT NOT NULL CHECK (name ~ '^[a-z][a-z0-9_]{0,63}$'),
    CHECK (organization_id <> '00000000-0000-0000-0000-000000000000'::uuid),
    CHECK (organization_id IS NULL OR name NOT IN ('call_status', 'search_knowledge')),
    UNIQUE (scope_id, name),
    UNIQUE (id, name),
    UNIQUE (id, scope_id, name)
);

CREATE TABLE IF NOT EXISTS tool_versions (
    tool_id UUID NOT NULL,
    name TEXT NOT NULL,
    FOREIGN KEY (tool_id, name) REFERENCES tools(id, name),
    version INTEGER NOT NULL CHECK (version > 0),
    operation TEXT NOT NULL CHECK (operation IN ('read', 'write')),
    description TEXT NOT NULL,
    input_schema JSONB NOT NULL CHECK (jsonb_typeof(input_schema) = 'object'),
    output_schema JSONB NOT NULL CHECK (jsonb_typeof(output_schema) = 'object'),
    executor_kind TEXT NOT NULL CHECK (length(btrim(executor_kind)) > 0),
    configuration JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(configuration) = 'object'),
    PRIMARY KEY (tool_id, version),
    UNIQUE (tool_id, name, version, operation)
);

CREATE FUNCTION reject_tool_version_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'tool versions are immutable';
END;
$$;

CREATE TRIGGER enforce_immutable_tool_version
BEFORE UPDATE OR DELETE ON tool_versions
FOR EACH ROW EXECUTE FUNCTION reject_tool_version_change();

INSERT INTO tools (name) VALUES ('call_status'), ('search_knowledge');
INSERT INTO tool_versions (
    tool_id, name, version, operation, description, input_schema, output_schema, executor_kind
)
VALUES (
    (SELECT id FROM tools WHERE organization_id IS NULL AND name = 'call_status'),
    'call_status', 1, 'read', 'Read current call state',
    '{
        "type": "object",
        "properties": {},
        "additionalProperties": false
    }',
    '{
        "type": "object",
        "properties": {
            "state": {
                "type": "string",
                "description": "Current call state",
                "maxLength": 32
            }
        },
        "required": [
            "state"
        ],
        "additionalProperties": false
    }',
    'call_status'
), (
    (SELECT id FROM tools WHERE organization_id IS NULL AND name = 'search_knowledge'),
    'search_knowledge', 1, 'read', 'Find excerpts in attached Knowledge',
    '{
        "type": "object",
        "properties": {
            "query": {
                "type": "string",
                "description": "Search query",
                "minLength": 1,
                "maxLength": 1000
            }
        },
        "required": [
            "query"
        ],
        "additionalProperties": false
    }',
    '{
        "type": "object",
        "properties": {
            "excerpts": {
                "type": "array",
                "description": "Matching excerpts",
                "maxItems": 3,
                "items": {
                    "type": "object",
                    "properties": {
                        "source_id": {
                            "type": "string",
                            "description": "Source identifier",
                            "minLength": 36,
                            "maxLength": 36
                        },
                        "text": {
                            "type": "string",
                            "description": "Excerpt text",
                            "maxLength": 1400
                        }
                    },
                    "required": [
                        "source_id",
                        "text"
                    ],
                    "additionalProperties": false
                }
            }
        },
        "required": [
            "excerpts"
        ],
        "additionalProperties": false
    }',
    'search_knowledge'
);

CREATE TABLE IF NOT EXISTS agent_tools (
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    tool_id UUID NOT NULL DEFAULT gen_random_uuid(),
    definition_id UUID NOT NULL,
    tool_scope_id UUID NOT NULL,
    CHECK (tool_scope_id IN (organization_id, '00000000-0000-0000-0000-000000000000'::uuid)),
    operation TEXT NOT NULL,
    tool_version INTEGER NOT NULL,
    configuration JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,

    CONSTRAINT pk_agent_tools PRIMARY KEY (tool_id),
    CONSTRAINT uq_agent_tools_binding_scope UNIQUE (agent_id, tool_id, operation, organization_id, name, tool_version),
    FOREIGN KEY (definition_id, tool_scope_id, name) REFERENCES tools(id, scope_id, name),
    FOREIGN KEY (definition_id, name, tool_version, operation)
        REFERENCES tool_versions(tool_id, name, version, operation),
    CONSTRAINT fk_agent_tools_agent_scope
        FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_agent_tools_name CHECK (length(trim(name)) > 0),
    CONSTRAINT chk_agent_tools_status CHECK (status IN ('active', 'disabled')),
    CONSTRAINT chk_agent_tools_operation CHECK (length(trim(operation)) > 0),
    CONSTRAINT chk_agent_tools_configuration CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE FUNCTION reject_agent_tool_identity_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.tool_id, NEW.organization_id, NEW.agent_id, NEW.definition_id, NEW.tool_scope_id,
           NEW.name, NEW.tool_version, NEW.operation)
        IS DISTINCT FROM
       ROW(OLD.tool_id, OLD.organization_id, OLD.agent_id, OLD.definition_id, OLD.tool_scope_id,
           OLD.name, OLD.tool_version, OLD.operation) THEN
        RAISE EXCEPTION 'agent tool binding identity is immutable';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER enforce_immutable_agent_tool_identity
BEFORE UPDATE ON agent_tools
FOR EACH ROW EXECUTE FUNCTION reject_agent_tool_identity_change();

CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_tools_active_name
    ON agent_tools (agent_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL;

CREATE VIEW configured_agents AS
SELECT a.*,
    (a.status = 'active' AND a.deleted_at IS NULL AND (
        SELECT count(*) = 3
        FROM provider_bindings b
        JOIN provider_credentials c
          ON c.id = b.credential_id AND c.organization_id = b.organization_id
        WHERE b.agent_id = a.id AND b.organization_id = a.organization_id
          AND c.revoked_at IS NULL AND c.verified_at IS NOT NULL
    ))::boolean AS ready,
    (
        SELECT jsonb_object_agg(b.role, jsonb_build_object(
            'provider', b.provider,
            'model', b.model,
            'credential_id', b.credential_id
        ))
        FROM provider_bindings b
        WHERE b.agent_id = a.id AND b.organization_id = a.organization_id
        HAVING count(*) = 3
    )::jsonb AS model_configuration,
    (t.tool_id IS NOT NULL)::boolean AS allow_call_status,
    t.tool_id AS call_status_tool_id
FROM agents a
LEFT JOIN agent_tools t
  ON t.agent_id = a.id AND t.organization_id = a.organization_id
 AND t.name = 'call_status' AND t.operation = 'read'
 AND t.status = 'active' AND t.deleted_at IS NULL;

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
        FOREIGN KEY (agent_id, tool_id, operation, organization_id, tool_name, tool_version)
        REFERENCES agent_tools(agent_id, tool_id, operation, organization_id, name, tool_version)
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
       s.runtime_instance_id, s.generation, b.tool_id, b.name, b.operation, b.tool_version,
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
JOIN agent_tools b
  ON b.agent_id = s.agent_id AND b.organization_id = s.organization_id
 AND b.tool_id = ANY(s.tool_bindings)
JOIN tools d ON d.id = b.definition_id AND d.organization_id IS NULL
WHERE s.state = 'active'
  AND s.updated_at > statement_timestamp() - interval '30 seconds'
  AND c.state IN ('answered', 'active') AND c.ended_at IS NULL
  AND (s.id <> c.id OR c.updated_at > statement_timestamp() - interval '20 seconds')
  AND a.status = 'active' AND a.deleted_at IS NULL
  AND w.status IN ('registered', 'draining')
  AND b.status = 'active' AND b.deleted_at IS NULL
  AND b.operation = 'read' AND b.tool_version = 1
  AND (b.name = 'call_status' OR (b.name = 'search_knowledge' AND s.allow_knowledge_search));

CREATE INDEX IF NOT EXISTS idx_tool_invocations_interrupted_reads
    ON tool_invocations (consumed_at, id)
    WHERE state = 'executing' AND operation = 'read';
