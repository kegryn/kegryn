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
