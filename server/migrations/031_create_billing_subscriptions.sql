CREATE TABLE IF NOT EXISTS billing_subscriptions (
    paddle_subscription_id TEXT PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    paddle_product_id TEXT NOT NULL,
    paddle_price_id TEXT NOT NULL,
    plan_code TEXT NOT NULL,
    extra_lines INTEGER NOT NULL DEFAULT 0,
    funded_lines INTEGER NOT NULL DEFAULT 0 CHECK (funded_lines BETWEEN 0 AND extra_lines),
    lines_reduced_at TIMESTAMPTZ,
    status TEXT NOT NULL,
    period_start TIMESTAMPTZ,
    period_end TIMESTAMPTZ,
    scheduled_action TEXT,
    scheduled_at TIMESTAMPTZ,
    failed_period_start TIMESTAMPTZ,
    provider_updated_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT billing_subscriptions_extra_lines_check CHECK (
        extra_lines BETWEEN 0 AND 250
    ),
    CONSTRAINT billing_subscriptions_core_extra_lines_check CHECK (
        plan_code <> 'core' OR extra_lines <= 10
    ),
    CONSTRAINT billing_subscriptions_extra_lines_plan_check CHECK (
        extra_lines = 0 OR plan_code IN ('core', 'shield')
    ),
    CONSTRAINT chk_billing_subscriptions_plan CHECK (
        plan_code IN ('core', 'shield', 'sovereign')
    ),
    CONSTRAINT chk_billing_subscriptions_status CHECK (
        status IN ('active', 'past_due', 'paused', 'canceled')
    ),
    CONSTRAINT chk_billing_subscriptions_period CHECK (
        (period_start IS NULL AND period_end IS NULL)
        OR (period_start IS NOT NULL AND period_end IS NOT NULL AND period_end > period_start)
    ),
    CONSTRAINT chk_billing_subscriptions_ids CHECK (
        length(trim(paddle_subscription_id)) > 0
        AND length(trim(paddle_product_id)) > 0
        AND length(trim(paddle_price_id)) > 0
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_billing_subscriptions_current
    ON billing_subscriptions (organization_id)
    WHERE status <> 'canceled';

CREATE INDEX IF NOT EXISTS idx_billing_subscriptions_organization_created
    ON billing_subscriptions (organization_id, created_at DESC);

CREATE TRIGGER set_billing_subscriptions_updated_at
BEFORE UPDATE ON billing_subscriptions
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
