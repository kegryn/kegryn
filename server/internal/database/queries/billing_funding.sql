-- name: RecordBillingFunding :exec
INSERT INTO billing_funding (
    transaction_id,
    organization_id,
    customer_id,
    subscription_id,
    period_end,
    total_cents,
    granted_micros,
    is_upgrade
)
VALUES (
    sqlc.arg(transaction_id),
    sqlc.arg(organization_id),
    sqlc.arg(customer_id),
    sqlc.narg(subscription_id),
    sqlc.narg(period_end),
    sqlc.arg(total_cents),
    sqlc.arg(granted_micros),
    sqlc.arg(is_upgrade)
);

-- name: LockBillingFunding :one
SELECT *
FROM billing_funding
WHERE transaction_id = sqlc.arg(transaction_id)
FOR UPDATE;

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
    WHERE transaction_id = sqlc.arg(transaction_id)
      AND status IN ('approved', 'reversed')
), amounts AS (
    SELECT
        refunds + GREATEST(0, charges - GREATEST(reversed, restorations)) AS revoked,
        warnings > GREATEST(cleared, releases) AS disputed
    FROM totals
)
UPDATE billing_funding f
SET
    reversed_micros = LEAST(
        f.granted_micros,
        ROUND(f.granted_micros * amounts.revoked / f.total_cents)
    )::bigint,
    disputed = amounts.disputed
FROM amounts
WHERE f.transaction_id = sqlc.arg(transaction_id)
RETURNING f.reversed_micros;

-- name: BillingSpendingState :one
SELECT
    statement_timestamp()::timestamptz AS observed_at,
    EXISTS (
        SELECT 1
        FROM billing_funding
        WHERE organization_id = sqlc.arg(organization_id)
          AND disputed
    ) AS disputed;
