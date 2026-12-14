CREATE TABLE IF NOT EXISTS billing_credit_balances (
    organization_id UUID PRIMARY KEY REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    prepaid_micros BIGINT NOT NULL DEFAULT 0,
    monthly_micros BIGINT NOT NULL DEFAULT 0,
    monthly_expires_at TIMESTAMPTZ,
    last_grant_end TIMESTAMPTZ,
    paid_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    paid_price_id TEXT,
    prepaid_debt BIGINT NOT NULL DEFAULT 0 CHECK (prepaid_debt >= 0),
    monthly_debt BIGINT NOT NULL DEFAULT 0 CHECK (monthly_debt >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_billing_credit_balances_nonnegative CHECK (
        prepaid_micros >= 0 AND monthly_micros >= 0
    ),
    CONSTRAINT chk_billing_credit_balances_monthly_expiry CHECK (
        monthly_micros = 0 OR monthly_expires_at IS NOT NULL
    )
);

CREATE TRIGGER set_billing_credit_balances_updated_at
BEFORE UPDATE ON billing_credit_balances
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
