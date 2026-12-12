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
