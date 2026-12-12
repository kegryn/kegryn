-- name: CreateProviderCredential :one
INSERT INTO provider_credentials (
    id,
    organization_id,
    provider,
    name,
    ciphertext
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (organization_id, provider, name)
    WHERE revoked_at IS NULL
DO NOTHING
RETURNING id, provider, name, created_at;

-- name: ListProviderCredentials :many
SELECT id, provider, name, created_at, revoked_at
FROM provider_credentials
WHERE organization_id = $1
ORDER BY created_at DESC, id;

-- name: GetProviderCredential :one
SELECT ciphertext
FROM provider_credentials
WHERE organization_id = $1
  AND id = $2
  AND provider = $3
  AND revoked_at IS NULL;

-- name: RevokeProviderCredential :one
UPDATE provider_credentials
SET
    revoked_at = statement_timestamp(),
    ciphertext = ''
WHERE organization_id = $1
  AND id = $2
  AND revoked_at IS NULL
RETURNING id;

-- name: UpsertProviderBinding :one
INSERT INTO provider_bindings (
    organization_id,
    agent_id,
    role,
    provider,
    model,
    credential_id
)
SELECT
    c.organization_id,
    sqlc.arg(agent_id),
    sqlc.arg(role),
    c.provider,
    sqlc.arg(model),
    c.id
FROM provider_credentials c
WHERE c.organization_id = sqlc.arg(organization_id)
  AND c.id = sqlc.arg(credential_id)
  AND c.provider = sqlc.arg(provider)
  AND c.revoked_at IS NULL
FOR SHARE OF c
ON CONFLICT (agent_id, role) DO UPDATE
SET provider = EXCLUDED.provider,
    model = EXCLUDED.model,
    credential_id = EXCLUDED.credential_id
WHERE provider_bindings.organization_id = EXCLUDED.organization_id
RETURNING credential_id;
