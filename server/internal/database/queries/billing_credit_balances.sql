-- name: CreateBillingCreditBalance :one
INSERT INTO billing_credit_balances (organization_id)
VALUES (sqlc.arg(organization_id))
ON CONFLICT (organization_id) DO NOTHING
RETURNING *;

-- name: GetBillingCreditBalance :one
SELECT *
FROM billing_credit_balances
WHERE organization_id = sqlc.arg(organization_id);

-- name: LockBillingCreditBalance :one
SELECT *
FROM billing_credit_balances
WHERE organization_id = sqlc.arg(organization_id)
FOR UPDATE;

-- name: UpdateBillingCreditBalance :one
UPDATE billing_credit_balances
SET
    prepaid_micros = sqlc.arg(prepaid_micros),
    monthly_micros = sqlc.arg(monthly_micros),
    monthly_expires_at = sqlc.narg(monthly_expires_at)
WHERE organization_id = sqlc.arg(organization_id)
RETURNING *;
