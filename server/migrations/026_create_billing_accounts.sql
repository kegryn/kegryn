CREATE TABLE IF NOT EXISTS billing_accounts (
    organization_id UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE RESTRICT,
    paddle_customer_id TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_billing_accounts_paddle_customer CHECK (
        paddle_customer_id IS NULL OR length(trim(paddle_customer_id)) > 0
    )
);

CREATE TRIGGER set_billing_accounts_updated_at
BEFORE UPDATE ON billing_accounts
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
