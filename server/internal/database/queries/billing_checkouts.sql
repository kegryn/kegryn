-- name: BeginBillingCheckout :one
INSERT INTO billing_checkouts (organization_id, price_id)
SELECT sqlc.arg(organization_id)::uuid, sqlc.arg(price_id)::text
WHERE NOT EXISTS (
    SELECT 1
    FROM billing_subscriptions
    WHERE organization_id = sqlc.arg(organization_id)
      AND status <> 'canceled'
)
AND NOT EXISTS (
    SELECT 1 FROM billing_contracts
    WHERE organization_id = sqlc.arg(organization_id) AND ends_at > statement_timestamp()
)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: GetOpenBillingTransaction :one
SELECT transaction_id::text AS transaction_id
FROM billing_checkouts
WHERE organization_id = sqlc.arg(organization_id)
  AND price_id = sqlc.arg(price_id)
  AND closed_at IS NULL
  AND transaction_id IS NOT NULL;

-- name: SetBillingCheckoutTransaction :exec
UPDATE billing_checkouts
SET
    transaction_id = sqlc.arg(transaction_id)::text
WHERE id = sqlc.arg(id);

-- name: CancelBillingCheckout :exec
UPDATE billing_checkouts
SET
    closed_at = now()
WHERE transaction_id = sqlc.arg(transaction_id)::text
  AND closed_at IS NULL;

-- name: CompleteBillingCheckout :one
UPDATE billing_checkouts
SET
    closed_at = COALESCE(closed_at, now())
WHERE transaction_id = sqlc.arg(transaction_id)::text
  AND price_id = sqlc.arg(price_id)
RETURNING organization_id;

-- name: BillingCheckoutMatches :one
SELECT EXISTS (
    SELECT 1
    FROM billing_checkouts
    WHERE transaction_id = sqlc.arg(transaction_id)::text
      AND organization_id = sqlc.arg(organization_id)
      AND price_id = sqlc.arg(price_id)
);
