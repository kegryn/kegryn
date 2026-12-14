-- name: CreateBillingAccount :one
INSERT INTO billing_accounts (organization_id)
VALUES ($1)
ON CONFLICT (organization_id) DO NOTHING
RETURNING *;

-- name: GetBillingAccount :one
SELECT * FROM billing_accounts WHERE organization_id = $1;

-- name: GetBillingAccountByPaddleCustomer :one
SELECT * FROM billing_accounts WHERE paddle_customer_id = $1;

-- name: BindBillingPaddleCustomer :one
UPDATE billing_accounts
SET paddle_customer_id = sqlc.arg(paddle_customer_id)
WHERE organization_id = sqlc.arg(organization_id)
  AND (paddle_customer_id IS NULL OR paddle_customer_id = sqlc.arg(paddle_customer_id))
RETURNING *;
