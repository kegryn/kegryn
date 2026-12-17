CREATE TABLE IF NOT EXISTS auth_exchange_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    flow_id UUID NOT NULL UNIQUE REFERENCES auth_flows(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL UNIQUE,
    code_challenge TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_auth_exchange_codes_hash CHECK (code_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT chk_auth_exchange_codes_challenge CHECK (
        code_challenge ~ '^[A-Za-z0-9_-]{43}$'
    ),
    CONSTRAINT chk_auth_exchange_codes_expiry CHECK (expires_at > created_at)
);

CREATE INDEX IF NOT EXISTS idx_auth_exchange_codes_expires_at
    ON auth_exchange_codes (expires_at);
