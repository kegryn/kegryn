-- name: CreateBillingUsageRecord :one
INSERT INTO billing_usage_records (
    organization_id, meter, source_key, quantity, unit_price_micros,
    amount_micros, occurred_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (organization_id, meter, source_key) DO NOTHING
RETURNING *;

-- name: GetBillingUsageRecord :one
SELECT * FROM billing_usage_records
WHERE organization_id = $1 AND meter = $2 AND source_key = $3;

-- name: ListBillingUsageRecords :many
SELECT * FROM billing_usage_records
WHERE organization_id = $1 AND occurred_at >= $2 AND occurred_at < $3
ORDER BY occurred_at DESC, id DESC
LIMIT $4 OFFSET $5;
