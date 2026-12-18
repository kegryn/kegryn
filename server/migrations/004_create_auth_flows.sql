CREATE TABLE IF NOT EXISTS auth_flows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash TEXT NOT NULL UNIQUE,
    identifier CITEXT,
    change_session_id UUID,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    state TEXT NOT NULL DEFAULT 'identify',
    method TEXT,
    version BIGINT NOT NULL DEFAULT 1,
    verified_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_auth_flows_token_hash CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT chk_auth_flows_state CHECK (
        state IN ('identify', 'method', 'password', 'email_verification',
                  'registration', 'recovery', 'completed', 'cancelled')
    ),
    CONSTRAINT chk_auth_flows_method CHECK (method IN ('password', 'email_otp')),
    CONSTRAINT chk_auth_flows_version CHECK (version > 0),
    CONSTRAINT chk_auth_flows_expiry CHECK (expires_at > created_at),
    CONSTRAINT chk_auth_flows_completed CHECK (
        (state = 'completed') = (completed_at IS NOT NULL)
        AND (completed_at IS NULL OR (user_id IS NOT NULL AND verified_at IS NOT NULL))
    ),
    CONSTRAINT chk_auth_flows_cancelled CHECK (
        (state = 'cancelled') = (cancelled_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_flows_email_change
    ON auth_flows (user_id) WHERE change_session_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_auth_flows_expires_at
    ON auth_flows (expires_at);

CREATE INDEX IF NOT EXISTS idx_auth_flows_user_id
    ON auth_flows (user_id);

CREATE TRIGGER set_auth_flows_updated_at
BEFORE UPDATE ON auth_flows
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
