CREATE TABLE IF NOT EXISTS billing_topups (
    transaction_id TEXT PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    request_id UUID NOT NULL,
    amount_micros BIGINT NOT NULL CHECK (amount_micros >= 10000000),
    product_id TEXT NOT NULL,
    price_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    credited_at TIMESTAMPTZ,
    verify_after TIMESTAMPTZ NOT NULL DEFAULT now(),
    canceled_at TIMESTAMPTZ,
    UNIQUE (organization_id, request_id)
);

CREATE INDEX IF NOT EXISTS idx_billing_topups_verification
    ON billing_topups (verify_after, transaction_id)
    WHERE credited_at IS NULL AND canceled_at IS NULL;
