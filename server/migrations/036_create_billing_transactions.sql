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

CREATE TABLE IF NOT EXISTS billing_funding (
    transaction_id TEXT PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    customer_id TEXT NOT NULL,
    subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    period_end TIMESTAMPTZ,
    is_upgrade BOOLEAN NOT NULL DEFAULT false,
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    -- A standalone line purchase funds capacity without issuing usage credits.
    line_quantity INTEGER NOT NULL DEFAULT 0 CHECK (line_quantity BETWEEN 0 AND 250),
    granted_micros BIGINT NOT NULL CHECK (granted_micros >= 0),
    CHECK (granted_micros > 0 OR (line_quantity > 0 AND subscription_id IS NOT NULL)),
    lines_reversed BOOLEAN NOT NULL DEFAULT false,
    reversed_micros BIGINT NOT NULL DEFAULT 0 CHECK (reversed_micros BETWEEN 0 AND granted_micros),
    disputed BOOLEAN NOT NULL DEFAULT false,
    verify_after TIMESTAMPTZ NOT NULL DEFAULT now(),
    payment_mismatch BOOLEAN NOT NULL DEFAULT false,
    CHECK ((subscription_id IS NULL) = (period_end IS NULL))
);

CREATE INDEX IF NOT EXISTS billing_funding_org_period
    ON billing_funding (organization_id, period_end);

CREATE INDEX IF NOT EXISTS billing_funding_disputes
    ON billing_funding (organization_id) WHERE disputed OR payment_mismatch;

CREATE INDEX IF NOT EXISTS idx_billing_funding_verification
    ON billing_funding (verify_after, transaction_id);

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
