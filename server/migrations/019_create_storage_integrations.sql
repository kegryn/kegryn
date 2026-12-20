CREATE TABLE IF NOT EXISTS storage_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    endpoint_url TEXT NOT NULL,
    region TEXT NOT NULL DEFAULT 'us-east-1',
    bucket TEXT NOT NULL,
    object_prefix TEXT NOT NULL DEFAULT '',
    access_key_id TEXT NOT NULL,
    secret_access_key_ciphertext TEXT NOT NULL,
    kms_key_id TEXT NOT NULL DEFAULT '',
    record_calls BOOLEAN NOT NULL DEFAULT false,
    use_path_style BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_storage_integrations_id_org UNIQUE (id, organization_id),
    CONSTRAINT chk_storage_integrations_name CHECK (length(btrim(name)) BETWEEN 1 AND 128),
    CONSTRAINT chk_storage_integrations_endpoint CHECK (endpoint_url ~ '^https://[^[:space:]]+$'),
    CONSTRAINT chk_storage_integrations_region CHECK (length(btrim(region)) BETWEEN 1 AND 128),
    CONSTRAINT chk_storage_integrations_bucket CHECK (length(btrim(bucket)) BETWEEN 1 AND 255),
    CONSTRAINT chk_storage_integrations_access_key CHECK (length(btrim(access_key_id)) > 0),
    CONSTRAINT chk_storage_integrations_secret CHECK (length(btrim(secret_access_key_ciphertext)) > 0),
    CONSTRAINT chk_storage_integrations_status CHECK (status IN ('pending', 'active', 'retired', 'disabled'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_storage_integrations_active_org
    ON storage_integrations (organization_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_storage_integrations_organization
    ON storage_integrations (organization_id, created_at DESC, id DESC);

CREATE TRIGGER set_storage_integrations_updated_at
BEFORE UPDATE ON storage_integrations
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
