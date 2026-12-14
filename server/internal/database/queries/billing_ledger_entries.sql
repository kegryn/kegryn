-- name: AppendBillingLedgerEntry :one
INSERT INTO billing_ledger_entries (
    organization_id, bucket, amount_micros, kind, idempotency_key
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (organization_id, idempotency_key) DO NOTHING
RETURNING *;

-- name: GetBillingLedgerEntry :one
SELECT * FROM billing_ledger_entries
WHERE organization_id = $1 AND idempotency_key = $2;

-- name: ListBillingLedgerEntries :many
SELECT * FROM billing_ledger_entries
WHERE organization_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;
