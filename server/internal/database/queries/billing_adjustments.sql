-- name: SaveBillingAdjustment :execrows
INSERT INTO billing_adjustments (
    adjustment_id,
    transaction_id,
    action,
    status,
    amount_cents,
    provider_updated_at
)
VALUES (
    sqlc.arg(adjustment_id),
    sqlc.arg(transaction_id),
    sqlc.arg(action),
    sqlc.arg(status),
    sqlc.arg(amount_cents),
    sqlc.arg(provider_updated_at)
)
ON CONFLICT (adjustment_id) DO UPDATE
SET
    status = EXCLUDED.status,
    amount_cents = EXCLUDED.amount_cents,
    provider_updated_at = EXCLUDED.provider_updated_at
WHERE billing_adjustments.transaction_id = EXCLUDED.transaction_id
  AND billing_adjustments.action = EXCLUDED.action
  AND billing_adjustments.provider_updated_at < EXCLUDED.provider_updated_at;
