-- name: CreateBillingTopup :exec
INSERT INTO billing_topups (transaction_id, organization_id, request_id, amount_micros, product_id, price_id)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: FindBillingTopup :one
SELECT * FROM billing_topups WHERE organization_id = $1 AND request_id = $2;

-- name: LockBillingTopup :one
SELECT * FROM billing_topups WHERE transaction_id = $1 FOR UPDATE;

-- name: CompleteBillingTopup :exec
UPDATE billing_topups SET credited_at = statement_timestamp() WHERE transaction_id = $1;

-- name: AddBillingCredits :execrows
UPDATE billing_credit_balances
SET prepaid_micros = GREATEST(0, prepaid_micros - prepaid_debt + sqlc.arg(prepaid)::bigint),
    prepaid_debt = GREATEST(0, prepaid_debt - prepaid_micros - sqlc.arg(prepaid)::bigint),
    monthly_micros = GREATEST(0, monthly_micros - monthly_debt + sqlc.arg(monthly)::bigint),
    monthly_debt = GREATEST(0, monthly_debt - monthly_micros - sqlc.arg(monthly)::bigint)
WHERE organization_id = sqlc.arg(organization_id);
