-- One outstanding checkout per organization. Never trust client custom_data for ownership.
CREATE TABLE billing_checkouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    price_id TEXT NOT NULL,
    transaction_id TEXT UNIQUE,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_billing_open_checkout ON billing_checkouts (organization_id)
    WHERE closed_at IS NULL;

CREATE TABLE billing_paddle_events (
    event_id TEXT PRIMARY KEY CHECK (btrim(event_id) <> ''),
    event_type TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Keep a permanent high-water mark after monthly credits expire.
ALTER TABLE billing_credit_balances ADD COLUMN last_grant_end TIMESTAMPTZ,
    ADD COLUMN paid_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    ADD COLUMN paid_price_id TEXT;
