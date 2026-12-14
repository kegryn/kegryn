CREATE TABLE IF NOT EXISTS billing_contracts (
    organization_id UUID PRIMARY KEY REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    concurrent_calls INTEGER NOT NULL CHECK (concurrent_calls >= 250),
    seats INTEGER NOT NULL CHECK (seats > 0),
    retention_days INTEGER NOT NULL CHECK (retention_days BETWEEN 1 AND 36500),
    runtime_second_micros BIGINT NOT NULL CHECK (runtime_second_micros BETWEEN 1 AND 500),
    authorization_token_micros BIGINT NOT NULL CHECK (authorization_token_micros BETWEEN 1 AND 1000),
    CHECK (ends_at > starts_at)
);
