-- One outstanding checkout per organization. Never trust client custom_data for ownership.
CREATE TABLE IF NOT EXISTS billing_checkouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    price_id TEXT NOT NULL,
    transaction_id TEXT UNIQUE,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_billing_open_checkout ON billing_checkouts (organization_id)
    WHERE closed_at IS NULL;

CREATE TABLE IF NOT EXISTS billing_paddle_events (
    event_id TEXT PRIMARY KEY CHECK (btrim(event_id) <> ''),
    event_type TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Keep a permanent high-water mark after monthly credits expire.
ALTER TABLE billing_credit_balances ADD COLUMN IF NOT EXISTS last_grant_end TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS paid_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    ADD COLUMN IF NOT EXISTS paid_price_id TEXT;
