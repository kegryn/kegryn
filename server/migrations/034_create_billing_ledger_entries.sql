CREATE TABLE IF NOT EXISTS billing_ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    bucket TEXT NOT NULL,
    kind TEXT NOT NULL,
    amount_micros BIGINT NOT NULL,
    idempotency_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_billing_ledger_entries_idempotency UNIQUE (organization_id, idempotency_key),
    CONSTRAINT chk_billing_ledger_entries_bucket CHECK (bucket IN ('prepaid', 'monthly')),
    CONSTRAINT chk_billing_ledger_entries_kind CHECK (
        kind IN ('topup', 'grant', 'usage', 'expiry', 'adjustment', 'refund')
    ),
    CONSTRAINT chk_billing_ledger_entries_amount CHECK (amount_micros <> 0),
    CONSTRAINT chk_billing_ledger_entries_key CHECK (length(trim(idempotency_key)) > 0),
    CONSTRAINT chk_billing_ledger_entries_direction CHECK (
        (kind IN ('topup', 'grant') AND amount_micros > 0)
        OR (kind IN ('usage', 'expiry', 'refund') AND amount_micros < 0)
        OR kind = 'adjustment'
    ),
    CONSTRAINT chk_billing_ledger_entries_bucket_kind CHECK (
        (kind <> 'topup' OR bucket = 'prepaid')
        AND (kind NOT IN ('grant', 'expiry') OR bucket = 'monthly')
    )
);

CREATE INDEX IF NOT EXISTS idx_billing_ledger_entries_organization_created
    ON billing_ledger_entries (organization_id, created_at DESC, id);

CREATE OR REPLACE FUNCTION reject_billing_ledger_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'billing ledger entries are append-only';
END;
$$;

CREATE TRIGGER protect_billing_ledger_entries
BEFORE UPDATE OR DELETE OR TRUNCATE ON billing_ledger_entries
FOR EACH STATEMENT
EXECUTE FUNCTION reject_billing_ledger_mutation();
