CREATE TABLE IF NOT EXISTS billing_reservations (
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id),
    call_id UUID NOT NULL,
    session_id UUID NOT NULL REFERENCES runtime_sessions(id),
    generation BIGINT NOT NULL CHECK (generation > 0),
    monthly_micros BIGINT NOT NULL CHECK (monthly_micros >= 0),
    prepaid_micros BIGINT NOT NULL CHECK (prepaid_micros >= 0),
    expires_at TIMESTAMPTZ NOT NULL,
    unit_price_micros BIGINT NOT NULL CHECK (unit_price_micros BETWEEN 1 AND 500),
    charged_seconds BIGINT NOT NULL DEFAULT 0 CHECK (charged_seconds >= 0),
    grant_end TIMESTAMPTZ,

    PRIMARY KEY (organization_id, call_id),
    FOREIGN KEY (call_id, organization_id) REFERENCES calls (id, organization_id),
    CHECK (monthly_micros > 0 OR prepaid_micros > 0)
);

CREATE INDEX IF NOT EXISTS idx_billing_reservation_expiry
    ON billing_reservations (expires_at);
