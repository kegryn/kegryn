-- name: AppendBillingLedgerEntry :one
INSERT INTO billing_ledger_entries (
    organization_id,
    bucket,
    amount_micros,
    kind,
    idempotency_key
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(bucket),
    sqlc.arg(amount_micros),
    sqlc.arg(kind),
    sqlc.arg(idempotency_key)
)
ON CONFLICT (organization_id, idempotency_key) DO NOTHING
RETURNING *;

-- name: GetBillingLedgerEntry :one
SELECT *
FROM billing_ledger_entries
WHERE organization_id = sqlc.arg(organization_id)
  AND idempotency_key = sqlc.arg(idempotency_key);

-- name: ListBillingLedgerEntries :many
SELECT *
FROM billing_ledger_entries
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)
OFFSET sqlc.arg(page_offset);

-- name: ReconcileBillingLedger :one
-- The wallet lock serializes this snapshot with usage, escrow and payments.
WITH ledger AS (
    SELECT
        COALESCE(SUM(amount_micros) FILTER (WHERE bucket = 'monthly'), 0) AS monthly,
        COALESCE(SUM(amount_micros) FILTER (WHERE bucket = 'prepaid'), 0) AS prepaid
    FROM billing_ledger_entries
    WHERE organization_id = sqlc.arg(organization_id)
), escrow AS (
    SELECT
        COALESCE(SUM(monthly_micros), 0) AS monthly,
        COALESCE(SUM(prepaid_micros), 0) AS prepaid
    FROM billing_reservations
    WHERE organization_id = sqlc.arg(organization_id)
)
SELECT
    (ledger.monthly - escrow.monthly - b.monthly_micros + b.monthly_debt)::bigint AS monthly_delta,
    (ledger.prepaid - escrow.prepaid - b.prepaid_micros + b.prepaid_debt)::bigint AS prepaid_delta
FROM billing_credit_balances b
CROSS JOIN ledger
CROSS JOIN escrow
WHERE b.organization_id = sqlc.arg(organization_id);

-- name: ListBillingLedger :many
SELECT id, bucket, kind, amount_micros, created_at
FROM billing_ledger_entries
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at < sqlc.narg(date_to))
ORDER BY created_at DESC, id
LIMIT sqlc.arg(page_size)::int
OFFSET sqlc.arg(page_offset)::int;
