-- 006_create_tenant_tokens.sql
CREATE TABLE IF NOT EXISTS tenant_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    created_by   UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name         TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    token_hash   TEXT NOT NULL,
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_tenant_tokens_hash UNIQUE (token_hash),
    CONSTRAINT chk_tenant_tokens_expires_after_created
        CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE INDEX IF NOT EXISTS idx_tenant_tokens_tenant_id
    ON tenant_tokens (tenant_id);

CREATE TRIGGER trg_tenant_tokens_set_updated_at
    BEFORE UPDATE ON tenant_tokens
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();