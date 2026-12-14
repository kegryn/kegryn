CREATE TABLE IF NOT EXISTS billing_adjustments (
    adjustment_id TEXT PRIMARY KEY,
    transaction_id TEXT NOT NULL REFERENCES billing_funding(transaction_id),
    action TEXT NOT NULL,
    status TEXT NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    provider_updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS billing_adjustments_transaction
    ON billing_adjustments (transaction_id);
