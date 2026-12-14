CREATE TABLE IF NOT EXISTS billing_recharges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    subscription_id TEXT NOT NULL REFERENCES billing_subscriptions(paddle_subscription_id),
    customer_id TEXT NOT NULL,
    product_id TEXT NOT NULL,
    amount_micros BIGINT NOT NULL CHECK (amount_micros >= 10000000),
    transaction_id TEXT UNIQUE,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'uncertain', 'failed', 'completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_billing_recharge_pending
    ON billing_recharges (organization_id)
    WHERE status IN ('pending', 'uncertain');

CREATE INDEX IF NOT EXISTS idx_billing_recharge_month
    ON billing_recharges (organization_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_billing_recharges_stale
    ON billing_recharges (created_at)
    WHERE status = 'pending';
