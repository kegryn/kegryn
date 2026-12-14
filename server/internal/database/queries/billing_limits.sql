-- Serialize organization capacity checks with the following write. Count in
-- a separate statement so a waiting READ COMMITTED transaction sees the winner.
-- name: LockBillingCapacity :one
SELECT id FROM organizations
WHERE id = sqlc.arg(organization_id)
FOR NO KEY UPDATE;

-- name: CountBillingCalls :one
SELECT COUNT(DISTINCT call_id)
FROM runtime_sessions
WHERE organization_id = sqlc.arg(organization_id)
  AND state IN ('starting', 'active', 'stopping');

-- name: CountBillingSeats :one
SELECT COUNT(*) FROM organization_members
WHERE organization_id = sqlc.arg(organization_id)
  AND status = 'active';
