-- name: CreateBillingUsageRecord :one
INSERT INTO billing_usage_records (
    organization_id,
    meter,
    source_key,
    quantity,
    unit_price_micros,
    amount_micros,
    occurred_at
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(meter),
    sqlc.arg(source_key),
    sqlc.arg(quantity),
    sqlc.arg(unit_price_micros),
    sqlc.arg(amount_micros),
    sqlc.arg(occurred_at)
)
ON CONFLICT (organization_id, meter, source_key) DO NOTHING
RETURNING *;

-- name: GetBillingUsageRecord :one
SELECT *
FROM billing_usage_records
WHERE organization_id = sqlc.arg(organization_id)
  AND meter = sqlc.arg(meter)
  AND source_key = sqlc.arg(source_key);

-- name: ListBillingUsageRecords :many
SELECT *
FROM billing_usage_records
WHERE organization_id = sqlc.arg(organization_id)
  AND occurred_at >= sqlc.arg(start_at)
  AND occurred_at < sqlc.arg(end_at)
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(page_size)
OFFSET sqlc.arg(page_offset);

-- name: ListBillingUsage :many
SELECT id, meter, quantity, unit_price_micros, amount_micros, occurred_at
FROM billing_usage_records
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR occurred_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR occurred_at < sqlc.narg(date_to))
ORDER BY occurred_at DESC, id
LIMIT sqlc.arg(page_size)::int
OFFSET sqlc.arg(page_offset)::int;
