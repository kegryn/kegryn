ALTER TABLE billing_subscriptions
    ADD COLUMN IF NOT EXISTS scheduled_action TEXT,
    ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS failed_period_start TIMESTAMPTZ;

ALTER TABLE billing_credit_balances
    ADD COLUMN IF NOT EXISTS prepaid_debt BIGINT NOT NULL DEFAULT 0 CHECK (prepaid_debt >= 0),
    ADD COLUMN IF NOT EXISTS monthly_debt BIGINT NOT NULL DEFAULT 0 CHECK (monthly_debt >= 0);

CREATE TABLE IF NOT EXISTS billing_funding (
    transaction_id TEXT PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    customer_id TEXT NOT NULL,
    subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    period_end TIMESTAMPTZ,
    is_upgrade BOOLEAN NOT NULL DEFAULT false,
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    granted_micros BIGINT NOT NULL CHECK (granted_micros > 0),
    reversed_micros BIGINT NOT NULL DEFAULT 0 CHECK (reversed_micros BETWEEN 0 AND granted_micros),
    disputed BOOLEAN NOT NULL DEFAULT false,
    CHECK ((subscription_id IS NULL) = (period_end IS NULL))
);
CREATE INDEX IF NOT EXISTS billing_funding_org_period ON billing_funding (organization_id, period_end);
CREATE INDEX IF NOT EXISTS billing_funding_disputes ON billing_funding (organization_id) WHERE disputed;

CREATE TABLE IF NOT EXISTS billing_adjustments (
    adjustment_id TEXT PRIMARY KEY,
    transaction_id TEXT NOT NULL REFERENCES billing_funding(transaction_id),
    action TEXT NOT NULL,
    status TEXT NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    provider_updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS billing_adjustments_transaction ON billing_adjustments (transaction_id);
