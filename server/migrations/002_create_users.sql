-- 002_create_users.sql
CREATE TABLE IF NOT EXISTS users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identity_issuer  TEXT NOT NULL,
    identity_subject TEXT NOT NULL,
    email            CITEXT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_users_identity UNIQUE (identity_issuer, identity_subject),
    CONSTRAINT uq_users_email UNIQUE (email)
);

CREATE TRIGGER trg_users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
