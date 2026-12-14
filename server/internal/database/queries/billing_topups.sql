-- name: CreateBillingTopup :exec
INSERT INTO billing_topups (
    transaction_id,
    organization_id,
    request_id,
    amount_micros,
    product_id,
    price_id
)
VALUES (
    sqlc.arg(transaction_id),
    sqlc.arg(organization_id),
    sqlc.arg(request_id),
    sqlc.arg(amount_micros),
    sqlc.arg(product_id),
    sqlc.arg(price_id)
);

-- name: FindBillingTopup :one
SELECT *
FROM billing_topups
WHERE organization_id = sqlc.arg(organization_id)
  AND request_id = sqlc.arg(request_id);

-- name: LockBillingTopup :one
SELECT *
FROM billing_topups
WHERE transaction_id = sqlc.arg(transaction_id)
FOR UPDATE;

-- name: CompleteBillingTopup :exec
UPDATE billing_topups
SET
    credited_at = statement_timestamp()
WHERE transaction_id = sqlc.arg(transaction_id);
