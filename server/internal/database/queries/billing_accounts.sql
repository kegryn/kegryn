-- name: CreateBillingAccount :one
INSERT INTO billing_accounts (organization_id)
VALUES (sqlc.arg(organization_id))
ON CONFLICT (organization_id) DO NOTHING
RETURNING *;

-- name: GetBillingAccount :one
SELECT *
FROM billing_accounts
WHERE organization_id = sqlc.arg(organization_id);

-- name: GetBillingAccountByPaddleCustomer :one
SELECT *
FROM billing_accounts
WHERE paddle_customer_id = sqlc.arg(paddle_customer_id)::text;

-- name: BindBillingPaddleCustomer :one
UPDATE billing_accounts
SET
    paddle_customer_id = sqlc.arg(paddle_customer_id)::text
WHERE organization_id = sqlc.arg(organization_id)
  AND (paddle_customer_id IS NULL OR paddle_customer_id = sqlc.arg(paddle_customer_id)::text)
RETURNING *;

-- name: EnsureBillingAccount :one
INSERT INTO billing_accounts (organization_id)
VALUES (sqlc.arg(organization_id))
ON CONFLICT (organization_id) DO UPDATE
SET
    organization_id = EXCLUDED.organization_id
RETURNING paddle_customer_id;
