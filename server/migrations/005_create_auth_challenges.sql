CREATE TABLE IF NOT EXISTS auth_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    flow_id UUID NOT NULL REFERENCES auth_flows(id) ON DELETE CASCADE,
    flow_version BIGINT NOT NULL,
    purpose TEXT NOT NULL,
    code_digest BYTEA NOT NULL,
    key_id TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 5,
    version BIGINT NOT NULL DEFAULT 1,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    delivery_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (delivery_status IN ('pending', 'accepted', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_auth_challenges_purpose CHECK (
        purpose IN ('email_login', 'email_verification', 'password_recovery', 'email_change')
    ),
    CONSTRAINT chk_auth_challenges_attempts CHECK (
        max_attempts > 0 AND attempts >= 0 AND attempts <= max_attempts
    ),
    CONSTRAINT chk_auth_challenges_digest CHECK (octet_length(code_digest) = 32),
    CONSTRAINT chk_auth_challenges_key_id CHECK (length(key_id) > 0),
    CONSTRAINT chk_auth_challenges_version CHECK (version > 0 AND flow_version > 0),
    CONSTRAINT chk_auth_challenges_expiry CHECK (expires_at > created_at),
    CONSTRAINT chk_auth_challenges_terminal CHECK (
        consumed_at IS NULL OR revoked_at IS NULL
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_challenges_active
    ON auth_challenges (flow_id, flow_version, purpose)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_auth_challenges_expires_at
    ON auth_challenges (expires_at);
