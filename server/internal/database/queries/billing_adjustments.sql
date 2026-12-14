-- name: RecordBillingFunding :exec
INSERT INTO billing_funding (transaction_id, organization_id, customer_id, subscription_id, period_end, total_cents, granted_micros, is_upgrade)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8);

-- name: LockBillingFunding :one
SELECT * FROM billing_funding WHERE transaction_id = $1 FOR UPDATE;

-- name: SaveBillingAdjustment :execrows
INSERT INTO billing_adjustments (adjustment_id,transaction_id,action,status,amount_cents,provider_updated_at)
VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (adjustment_id) DO UPDATE SET status = EXCLUDED.status,
    amount_cents = EXCLUDED.amount_cents, provider_updated_at = EXCLUDED.provider_updated_at
WHERE billing_adjustments.transaction_id = EXCLUDED.transaction_id
  AND billing_adjustments.action = EXCLUDED.action
  AND billing_adjustments.provider_updated_at < EXCLUDED.provider_updated_at;

-- name: ReconcileBillingFunding :one
-- A reverse event and a reversed original can describe the same dispute.
-- Never offset an unrelated refund with excess chargeback reversals.
WITH totals AS (
    SELECT
        COALESCE(SUM(amount_cents) FILTER (WHERE action = 'refund' AND status = 'approved'), 0) AS refunds,
        COALESCE(SUM(amount_cents) FILTER (WHERE action = 'chargeback'), 0) AS charges,
        COALESCE(SUM(amount_cents) FILTER (WHERE action = 'chargeback' AND status = 'reversed'), 0) AS reversed,
        COALESCE(SUM(amount_cents) FILTER (WHERE action = 'chargeback_reverse' AND status = 'approved'), 0) AS restorations,
        COUNT(*) FILTER (WHERE action = 'chargeback_warning') AS warnings,
        COUNT(*) FILTER (WHERE action = 'chargeback_warning' AND status = 'reversed') AS cleared,
        COUNT(*) FILTER (WHERE action = 'chargeback_warning_reverse' AND status = 'approved') AS releases
    FROM billing_adjustments
    WHERE transaction_id = sqlc.arg(transaction_id) AND status IN ('approved', 'reversed')
), amounts AS (
    SELECT refunds + GREATEST(0, charges - GREATEST(reversed, restorations)) AS revoked,
        warnings > GREATEST(cleared, releases) AS disputed
    FROM totals
)
UPDATE billing_funding f SET
    reversed_micros = LEAST(f.granted_micros, ROUND(f.granted_micros * amounts.revoked / f.total_cents))::bigint,
    disputed = amounts.disputed
FROM amounts
WHERE f.transaction_id = sqlc.arg(transaction_id)
RETURNING f.reversed_micros;
