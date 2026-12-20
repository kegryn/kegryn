-- name: ListAuditEventsByOrganizationID :many
SELECT
    id,
    organization_id,
    actor_type,
    actor_id,
    action,
    target_type,
    target_id,
    metadata,
    occurred_at
FROM audit_events
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(actor_type)::text IS NULL OR actor_type = sqlc.narg(actor_type)::text)
  AND (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(target_type)::text IS NULL OR target_type = sqlc.narg(target_type)::text)
  AND (sqlc.narg(target_id)::uuid IS NULL OR target_id = sqlc.narg(target_id)::uuid)
  AND (sqlc.narg(occurred_from)::timestamptz IS NULL OR occurred_at >= sqlc.narg(occurred_from)::timestamptz)
  AND (sqlc.narg(occurred_before)::timestamptz IS NULL OR occurred_at < sqlc.narg(occurred_before)::timestamptz)
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(action), lower(sqlc.narg(search)::text)) > 0)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'occurred_at:asc' THEN occurred_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'occurred_at:desc' THEN occurred_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'action:asc' THEN action END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'action:desc' THEN action END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(limit_count)::integer
OFFSET sqlc.arg(offset_count)::integer;

-- name: AuditAuthenticationFailure :exec
INSERT INTO audit_events (actor_type, action, target_type, target_id, metadata)
VALUES (
    'anonymous', 'identity.authentication.failed', 'authentication_attempt',
    sqlc.arg(attempt_id)::uuid,
    jsonb_build_object(
        'method', sqlc.arg(method)::text,
        'route', sqlc.arg(route)::text,
        'status', sqlc.arg(status)::integer
    )
);
