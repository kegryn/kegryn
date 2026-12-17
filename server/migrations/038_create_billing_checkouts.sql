-- One outstanding checkout per organization. Never trust client custom_data for ownership.
CREATE TABLE IF NOT EXISTS billing_checkouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    price_id TEXT NOT NULL,
    transaction_id TEXT UNIQUE,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_billing_open_checkout
    ON billing_checkouts (organization_id)
    WHERE closed_at IS NULL;
