CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email CITEXT NOT NULL UNIQUE,
    name TEXT,
    email_verified_at TIMESTAMPTZ,
    identity_issuer TEXT,
    identity_subject TEXT,
    UNIQUE (identity_issuer, identity_subject),
    CONSTRAINT chk_users_legacy_identity CHECK (
        (identity_issuer IS NULL) = (identity_subject IS NULL)
    ),
    disabled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_users_set_updated_at
BEFORE UPDATE ON users
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS users_active_idx
    ON users (id)
    WHERE disabled_at IS NULL;
