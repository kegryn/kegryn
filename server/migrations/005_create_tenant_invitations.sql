-- 005_create_tenant_invitations.sql
CREATE TABLE IF NOT EXISTS tenant_invitations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    invited_by  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    email       CITEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT 'member',
    token_hash  TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'revoked', 'expired')),
    expires_at  TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_tenant_invitations_token_hash UNIQUE (token_hash),
    CONSTRAINT chk_tenant_invitations_role
        CHECK (role IN ('admin', 'member'))
);

-- Prevent duplicate active pending invites for the same email in a tenant
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenant_invitations_pending_email
    ON tenant_invitations (tenant_id, email)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_tenant_invitations_tenant_status
    ON tenant_invitations (tenant_id, status);

CREATE INDEX IF NOT EXISTS idx_tenant_invitations_tenant_id
    ON tenant_invitations (tenant_id);

CREATE INDEX IF NOT EXISTS idx_tenant_invitations_email
    ON tenant_invitations (email);

CREATE INDEX IF NOT EXISTS idx_tenant_invitations_expires_at
    ON tenant_invitations (expires_at)
    WHERE status = 'pending';

CREATE TRIGGER trg_tenant_invitations_set_updated_at
    BEFORE UPDATE ON tenant_invitations
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();