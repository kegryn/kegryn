CREATE TABLE IF NOT EXISTS voice_agent_tool_secrets (
    tool_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    voice_agent_id UUID NOT NULL,
    secret_ciphertext TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT fk_voice_agent_tool_secrets_tool_scope
        FOREIGN KEY (tool_id, organization_id, voice_agent_id)
        REFERENCES voice_agent_tools(id, organization_id, voice_agent_id)
        ON DELETE CASCADE,

    CONSTRAINT chk_voice_agent_tool_secrets_ciphertext
        CHECK (length(btrim(secret_ciphertext)) > 0)
);

CREATE INDEX IF NOT EXISTS idx_voice_agent_tool_secrets_scope
    ON voice_agent_tool_secrets (organization_id, voice_agent_id);
