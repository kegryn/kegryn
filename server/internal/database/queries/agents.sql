-- name: CreateAgent :one
INSERT INTO agents (organization_id, name)
VALUES (sqlc.arg(organization_id), sqlc.arg(name))
RETURNING *;

-- name: GetAgent :one
SELECT *
FROM agents
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND deleted_at IS NULL
LIMIT 1;

-- name: CreateAgentVersion :one
INSERT INTO agent_versions (
    organization_id,
    agent_id,
    version,
    instructions,
    model_configuration
)
SELECT
    a.organization_id,
    a.id,
    (SELECT COALESCE(MAX(v.version), 0) + 1 FROM agent_versions v WHERE v.agent_id = a.id),
    sqlc.arg(instructions),
    sqlc.arg(model_configuration)
FROM agents AS a
WHERE a.organization_id = sqlc.arg(organization_id)
  AND a.id = sqlc.arg(agent_id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
RETURNING *;

-- name: GetAgentVersion :one
SELECT v.*
FROM agent_versions AS v
JOIN agents AS a
  ON a.id = v.agent_id
 AND a.organization_id = v.organization_id
WHERE v.organization_id = sqlc.arg(organization_id)
  AND v.id = sqlc.arg(id)
  AND a.status = 'active'
  AND a.deleted_at IS NULL
LIMIT 1;

-- name: ListAgents :many
SELECT * FROM agents
WHERE organization_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC, id;

-- name: UpdateAgent :one
UPDATE agents SET name = COALESCE(sqlc.narg(name), name),
    status = COALESCE(sqlc.narg(status), status)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: ArchiveAgent :one
UPDATE agents SET status = 'disabled', deleted_at = now()
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING id;

-- name: LockAgentForPublish :one
SELECT id FROM agents WHERE organization_id = $1 AND id = $2
    AND status = 'active' AND deleted_at IS NULL FOR UPDATE;

-- name: ListAgentVersions :many
SELECT * FROM agent_versions WHERE organization_id = $1 AND agent_id = $2
ORDER BY version DESC;

-- name: CreateRuntimeCredential :one
INSERT INTO runtime_credentials (id, organization_id, provider, ciphertext)
VALUES ($1, $2, $3, $4)
RETURNING id, provider, created_at;

-- name: ListRuntimeCredentials :many
SELECT id, provider, created_at FROM runtime_credentials
WHERE organization_id = $1 ORDER BY created_at DESC, id;

-- name: GetRuntimeCredential :one
SELECT ciphertext FROM runtime_credentials
WHERE organization_id = $1 AND id = $2 AND provider = $3;

-- name: RevokeRuntimeCredential :one
DELETE FROM runtime_credentials WHERE organization_id = $1 AND id = $2 RETURNING id;

-- name: SetVoiceRoute :one
INSERT INTO inbound_voice_versions (organization_id, phone_number_id, agent_version_id)
SELECT p.organization_id, p.id, v.id
FROM phone_numbers p
JOIN agent_versions v ON v.organization_id = p.organization_id
JOIN agents a ON a.id = v.agent_id AND a.organization_id = v.organization_id
WHERE p.organization_id = sqlc.arg(organization_id) AND p.id = sqlc.arg(phone_number_id)
  AND p.voice_enabled AND p.status = 'active'
  AND v.id = sqlc.arg(agent_version_id) AND a.status = 'active' AND a.deleted_at IS NULL
ON CONFLICT (phone_number_id) DO UPDATE SET agent_version_id = EXCLUDED.agent_version_id
WHERE inbound_voice_versions.organization_id = EXCLUDED.organization_id
RETURNING *;

-- name: GetVoiceRoute :one
SELECT * FROM inbound_voice_versions WHERE organization_id = $1 AND phone_number_id = $2;

-- name: RemoveVoiceRoute :one
DELETE FROM inbound_voice_versions WHERE organization_id = $1 AND phone_number_id = $2
RETURNING phone_number_id;
