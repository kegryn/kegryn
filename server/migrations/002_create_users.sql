-- 002_create_users.sql
CREATE TABLE IF NOT EXISTS users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identity_issuer  TEXT NOT NULL,
    identity_subject TEXT NOT NULL,
    email            CITEXT NOT NULL,
    email_verified   BOOLEAN NOT NULL DEFAULT FALSE,
    full_name        TEXT,
    avatar_url       TEXT,
    last_login_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_users_identity UNIQUE (identity_issuer, identity_subject),
    CONSTRAINT uq_users_email UNIQUE (email)
);

CREATE INDEX IF NOT EXISTS idx_users_identity
    ON users (identity_issuer, identity_subject);

CREATE INDEX IF NOT EXISTS users_verified_email_idx
    ON users (email)
    WHERE email_verified = true;
    
CREATE TRIGGER trg_users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();