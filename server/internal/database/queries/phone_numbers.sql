-- name: CreateBYOCPhoneNumber :one
INSERT INTO phone_numbers (
    organization_id,
    number,
    country_code,
    trunk_id,
    voice_enabled
)
SELECT
    sqlc.arg(organization_id) AS organization_id,
    sqlc.arg(number) AS number,
    sqlc.arg(country_code) AS country_code,
    sqlc.narg(trunk_id) AS trunk_id,
    COALESCE(sqlc.narg(voice_enabled), true) AS voice_enabled
FROM organizations AS o
LEFT JOIN trunks AS t
  ON t.id = sqlc.narg(trunk_id)::UUID
 AND t.organization_id = sqlc.arg(organization_id)
 AND t.status = 'active'
 AND t.direction IN ('inbound', 'bidirectional')
WHERE o.id = sqlc.arg(organization_id)
  AND o.status = 'active'
  AND o.deleted_at IS NULL
  AND (sqlc.narg(trunk_id)::UUID IS NULL OR t.id IS NOT NULL)
RETURNING *;

-- name: GetPhoneNumberByID :one
SELECT pn.*
FROM phone_numbers AS pn
JOIN organizations AS o ON o.id = pn.organization_id
WHERE pn.id = sqlc.arg(id)
  AND pn.organization_id = sqlc.arg(organization_id)
  AND pn.status <> 'released'
  AND o.status = 'active'
  AND o.deleted_at IS NULL
LIMIT 1;

-- name: GetPhoneNumberByNumber :one
SELECT pn.*
FROM phone_numbers AS pn
JOIN organizations AS o ON o.id = pn.organization_id
WHERE pn.number = sqlc.arg(number)
  AND pn.organization_id = sqlc.arg(organization_id)
  AND pn.status = 'active'
  AND o.status = 'active'
  AND o.deleted_at IS NULL
LIMIT 1;

-- name: ListPhoneNumbersByOrganizationID :many
SELECT *
FROM phone_numbers
WHERE organization_id = sqlc.arg(organization_id)
  AND status <> 'released'
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(country_code)::text IS NULL OR country_code = sqlc.narg(country_code)::text)
  AND (sqlc.narg(trunk_id)::uuid IS NULL OR trunk_id = sqlc.narg(trunk_id)::uuid)
  AND (sqlc.narg(voice_enabled)::boolean IS NULL OR voice_enabled = sqlc.narg(voice_enabled)::boolean)
ORDER BY created_at DESC, id DESC;

-- name: ListPhoneNumbersByCountry :many
SELECT *
FROM phone_numbers
WHERE organization_id = sqlc.arg(organization_id)
  AND country_code = sqlc.arg(country_code)
  AND status <> 'released'
ORDER BY number ASC;

-- name: UpdatePhoneNumber :one
UPDATE phone_numbers
SET
    voice_enabled = COALESCE(sqlc.narg(voice_enabled), voice_enabled),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND status = 'active'
RETURNING *;

-- name: SetBYOCPhoneNumberTrunk :one
UPDATE phone_numbers AS pn
SET
    trunk_id = sqlc.arg(trunk_id),
    updated_at = NOW()
FROM trunks AS t
WHERE pn.id = sqlc.arg(id)
  AND pn.organization_id = sqlc.arg(organization_id)
  AND pn.status = 'active'
  AND t.id = sqlc.arg(trunk_id)
  AND t.organization_id = pn.organization_id
  AND t.status = 'active'
  AND t.direction IN ('inbound', 'bidirectional')
RETURNING pn.*;

-- name: ReleaseBYOCPhoneNumber :one
UPDATE phone_numbers
SET
    status = 'released',
    trunk_id = NULL,
    voice_enabled = false,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND status IN ('active', 'disabled')
RETURNING *;


-- name: SetVoiceRoute :one
INSERT INTO inbound_voice_versions (
    organization_id,
    phone_number_id,
    agent_version_id
)
SELECT p.organization_id, p.id, v.id
FROM phone_numbers p
JOIN agent_versions v
  ON v.organization_id = p.organization_id
JOIN agents a
  ON a.id = v.agent_id
 AND a.organization_id = v.organization_id
WHERE p.organization_id = sqlc.arg(organization_id)
  AND p.id = sqlc.arg(phone_number_id)
  AND p.voice_enabled
  AND p.status = 'active'
  AND v.id = sqlc.arg(agent_version_id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
ON CONFLICT (phone_number_id) DO UPDATE
SET agent_version_id = EXCLUDED.agent_version_id
WHERE inbound_voice_versions.organization_id = EXCLUDED.organization_id
RETURNING *;

-- name: GetVoiceRoute :one
SELECT *
FROM inbound_voice_versions
WHERE organization_id = $1
  AND phone_number_id = $2;

-- name: RemoveVoiceRoute :one
DELETE FROM inbound_voice_versions
WHERE organization_id = $1
  AND phone_number_id = $2
RETURNING phone_number_id;
