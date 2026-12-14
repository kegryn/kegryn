CREATE TABLE IF NOT EXISTS billing_topups (
    transaction_id TEXT PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    request_id UUID NOT NULL,
    amount_micros BIGINT NOT NULL CHECK (amount_micros >= 10000000),
    product_id TEXT NOT NULL,
    price_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    credited_at TIMESTAMPTZ,
    UNIQUE (organization_id, request_id)
);
