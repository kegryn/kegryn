CREATE TABLE IF NOT EXISTS provider_credentials (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (length(btrim(provider)) BETWEEN 1 AND 64),
    name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
    ciphertext TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    verified_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    UNIQUE (id, organization_id, provider),
    -- Retain binding references while erasing the revoked key.
    CHECK ((revoked_at IS NULL AND length(btrim(ciphertext)) > 0)
        OR (revoked_at IS NOT NULL AND ciphertext = ''))
);

CREATE UNIQUE INDEX IF NOT EXISTS provider_credentials_active_name
    ON provider_credentials (organization_id, provider, name)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS provider_bindings (
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('stt', 'llm', 'tts')),
    provider TEXT NOT NULL,
    model TEXT NOT NULL CHECK (length(btrim(model)) BETWEEN 1 AND 255),
    credential_id UUID NOT NULL,

    PRIMARY KEY (agent_id, role),
    FOREIGN KEY (agent_id, organization_id)
        REFERENCES agents(id, organization_id) ON DELETE RESTRICT,
    FOREIGN KEY (credential_id, organization_id, provider)
        REFERENCES provider_credentials(id, organization_id, provider) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS provider_bindings_credential ON provider_bindings (credential_id);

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
