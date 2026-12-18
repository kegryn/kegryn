CREATE TABLE IF NOT EXISTS billing_usage (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    meter TEXT NOT NULL,
    source_key TEXT NOT NULL,
    quantity BIGINT NOT NULL,
    unit_price_micros BIGINT NOT NULL,
    amount_micros BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_billing_usage_source UNIQUE (organization_id, meter, source_key),
    CONSTRAINT chk_billing_usage_meter CHECK (
        meter IN ('runtime_second', 'authorization_token')
    ),
    CONSTRAINT chk_billing_usage_source CHECK (length(trim(source_key)) > 0),
    CONSTRAINT chk_billing_usage_quantity CHECK (quantity > 0),
    CONSTRAINT chk_billing_usage_unit_price CHECK (unit_price_micros > 0),
    CONSTRAINT chk_billing_usage_amount CHECK (
        amount_micros = quantity * unit_price_micros
    )
);

CREATE INDEX IF NOT EXISTS idx_billing_usage_organization_occurred
    ON billing_usage (organization_id, occurred_at DESC, id);
