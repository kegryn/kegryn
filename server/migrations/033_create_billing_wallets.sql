CREATE TABLE IF NOT EXISTS billing_wallets (
    organization_id UUID PRIMARY KEY REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    prepaid_micros BIGINT NOT NULL DEFAULT 0,
    monthly_micros BIGINT NOT NULL DEFAULT 0,
    monthly_expires_at TIMESTAMPTZ,
    last_grant_end TIMESTAMPTZ,
    paid_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    paid_price_id TEXT,
    prepaid_debt BIGINT NOT NULL DEFAULT 0 CHECK (prepaid_debt >= 0),
    monthly_debt BIGINT NOT NULL DEFAULT 0 CHECK (monthly_debt >= 0),
    threshold_micros BIGINT NOT NULL DEFAULT 5000000 CHECK (threshold_micros >= 0),
    recharge_micros BIGINT NOT NULL DEFAULT 0 CHECK (recharge_micros >= 0),
    recharge_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (recharge_limit_micros >= 0),
    recharge_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    max_call_seconds INTEGER NOT NULL DEFAULT 0 CHECK (max_call_seconds BETWEEN 0 AND 86400),
    daily_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (daily_limit_micros >= 0),
    daily_spent_micros BIGINT NOT NULL DEFAULT 0 CHECK (daily_spent_micros >= 0),
    usage_day DATE NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')::date,
    usage_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (usage_limit_micros >= 0),
    usage_month DATE NOT NULL DEFAULT (date_trunc('month', now() AT TIME ZONE 'UTC')::date),
    spent_micros BIGINT NOT NULL DEFAULT 0 CHECK (spent_micros >= 0),
    low_balance BOOLEAN NOT NULL DEFAULT false,
    ledger_mismatch BOOLEAN NOT NULL DEFAULT false,
    checked_at TIMESTAMPTZ,
    audited_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_billing_recharge_budget CHECK (
        recharge_subscription_id IS NULL OR (
            recharge_micros >= 10000000 AND recharge_micros > threshold_micros
            AND recharge_limit_micros >= recharge_micros
        )
    ),
    CONSTRAINT chk_billing_wallets_nonnegative CHECK (
        prepaid_micros >= 0 AND monthly_micros >= 0
    ),
    CONSTRAINT chk_billing_wallets_monthly_expiry CHECK (
        monthly_micros = 0 OR monthly_expires_at IS NOT NULL
    )
);

CREATE TRIGGER set_billing_wallets_updated_at
BEFORE UPDATE ON billing_wallets
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_billing_wallet_scan
    ON billing_wallets (checked_at NULLS FIRST, organization_id);
