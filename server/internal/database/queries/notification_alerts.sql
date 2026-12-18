-- name: ListAlertRecipients :many
SELECT u.email, o.name AS organization
FROM organizations o
JOIN organization_members m ON m.organization_id = o.id
JOIN users u ON u.id = m.user_id
WHERE o.id = sqlc.arg(organization_id)
  AND o.status = 'active' AND o.deleted_at IS NULL
  AND m.status = 'active'
  AND (NOT sqlc.arg(owner_only)::boolean OR m.role = 'owner')
  AND (sqlc.narg(user_id)::uuid IS NULL OR m.user_id = sqlc.narg(user_id))
  AND u.disabled_at IS NULL AND u.email_verified_at IS NOT NULL;

-- name: LockAlertMember :one
SELECT role FROM organization_members
WHERE organization_id = sqlc.arg(organization_id)
  AND user_id = sqlc.arg(user_id) AND status = 'active'
FOR UPDATE;

-- name: LockAlertOrganization :one
SELECT id FROM organizations
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
FOR UPDATE;

-- name: AlertAlreadyQueued :one
SELECT EXISTS (
    SELECT 1 FROM email_deliveries
    WHERE cancellation_key = sqlc.arg(cancellation_key)
      AND recipient = sqlc.arg(recipient) AND template = sqlc.arg(template)
);

-- name: LatestAlertFunding :one
SELECT id FROM billing_ledger
WHERE organization_id = sqlc.arg(organization_id)
  AND kind IN ('topup', 'grant')
ORDER BY created_at DESC, id DESC LIMIT 1;
