-- name: CreateCarrier :one
INSERT INTO carriers (organization_id, name)
SELECT o.id, sqlc.arg(name)
FROM organizations AS o
WHERE o.id = sqlc.arg(organization_id)
  AND o.status = 'active'
  AND o.deleted_at IS NULL
RETURNING *;

-- name: GetCarrier :one
SELECT *
FROM carriers
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id);

-- name: UpdateCarrier :one
UPDATE carriers
SET name = sqlc.arg(name)
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: DeleteCarrier :one
DELETE FROM carriers
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id)
RETURNING id;
