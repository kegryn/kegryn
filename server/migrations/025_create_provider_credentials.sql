CREATE TABLE IF NOT EXISTS provider_credentials (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (length(btrim(provider)) BETWEEN 1 AND 64),
    name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
    ciphertext TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,

    UNIQUE (id, organization_id, provider),
    -- Retain the identity for published versions, erase the revoked key.
    CHECK ((revoked_at IS NULL AND length(btrim(ciphertext)) > 0)
        OR (revoked_at IS NOT NULL AND ciphertext = ''))
);

CREATE UNIQUE INDEX IF NOT EXISTS provider_credentials_active_name
    ON provider_credentials (organization_id, provider, name)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS provider_bindings (
    organization_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('stt', 'llm', 'tts')),
    provider TEXT NOT NULL,
    model TEXT NOT NULL CHECK (length(btrim(model)) BETWEEN 1 AND 255),
    credential_id UUID NOT NULL,

    PRIMARY KEY (agent_version_id, role),
    FOREIGN KEY (agent_version_id, organization_id)
        REFERENCES agent_versions(id, organization_id) ON DELETE RESTRICT,
    FOREIGN KEY (credential_id, organization_id, provider)
        REFERENCES provider_credentials(id, organization_id, provider) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS provider_bindings_credential ON provider_bindings (credential_id);

CREATE TRIGGER reject_provider_binding_mutation
BEFORE UPDATE OR DELETE ON provider_bindings
FOR EACH ROW EXECUTE FUNCTION reject_agent_version_mutation();

-- Legacy versions retain their mounted secret references. New versions derive
-- the public model configuration from the three immutable bindings.
CREATE VIEW configured_agent_versions AS
SELECT v.id, v.organization_id, v.agent_id, v.version, v.instructions,
    CASE WHEN v.model_configuration <> '{}'::jsonb THEN v.model_configuration
         ELSE (
             SELECT jsonb_object_agg(b.role, jsonb_build_object(
                 'provider', b.provider, 'model', b.model, 'credential_id', b.credential_id
             ))
             FROM provider_bindings b
             WHERE b.agent_version_id = v.id AND b.organization_id = v.organization_id
         )
    END::jsonb AS model_configuration,
    v.created_at
FROM agent_versions v;
