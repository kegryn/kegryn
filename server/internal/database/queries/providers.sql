-- name: CreateProviderCredential :one
INSERT INTO provider_credentials (
    id,
    organization_id,
    provider,
    name,
    ciphertext,
    verified_at
)
VALUES ($1, $2, $3, $4, $5, statement_timestamp())
ON CONFLICT (organization_id, provider, name)
    WHERE revoked_at IS NULL
DO NOTHING
RETURNING id, provider, name, created_at, verified_at;

-- name: ListProviderCredentials :many
SELECT id, provider, name, created_at, verified_at, revoked_at
FROM provider_credentials
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at < sqlc.narg(date_to))
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name::text), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(provider)::text IS NULL OR provider = sqlc.narg(provider)::text)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:asc' THEN created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'created_at:desc' THEN created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:asc' THEN name END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name:desc' THEN name END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'provider:asc' THEN provider END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'provider:desc' THEN provider END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'verified_at:asc' THEN verified_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'verified_at:desc' THEN verified_at END DESC NULLS LAST,
    id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: GetProviderCredential :one
SELECT ciphertext
FROM provider_credentials
WHERE organization_id = $1
  AND id = $2
  AND provider = $3
  AND verified_at IS NOT NULL
  AND revoked_at IS NULL;

-- name: RevokeProviderCredential :one
UPDATE provider_credentials
SET
    revoked_at = statement_timestamp(),
    verified_at = NULL,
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
  AND c.verified_at IS NOT NULL
  AND c.ciphertext = sqlc.arg(verified_ciphertext)
FOR SHARE OF c
ON CONFLICT (agent_id, role) DO UPDATE
SET provider = EXCLUDED.provider,
    model = EXCLUDED.model,
    credential_id = EXCLUDED.credential_id
WHERE provider_bindings.organization_id = EXCLUDED.organization_id
RETURNING credential_id;

-- name: GetActiveProviderCredential :one
SELECT provider, ciphertext
FROM provider_credentials
WHERE organization_id = $1 AND id = $2 AND revoked_at IS NULL;

-- name: ListCredentialModels :many
SELECT DISTINCT b.role, b.model
FROM provider_bindings b
JOIN agents a ON a.id = b.agent_id AND a.organization_id = b.organization_id
WHERE b.organization_id = $1 AND b.credential_id = $2
  AND a.deleted_at IS NULL
ORDER BY b.role, b.model;

-- name: RotateProviderCredential :one
UPDATE provider_credentials
SET ciphertext = sqlc.arg(replacement),
    verified_at = statement_timestamp()
WHERE organization_id = sqlc.arg(organization_id)
  AND id = sqlc.arg(id)
  AND ciphertext = sqlc.arg(previous)
  AND revoked_at IS NULL
RETURNING id;

-- name: InvalidateProviderCredential :execrows
UPDATE provider_credentials
SET verified_at = NULL
WHERE organization_id = $1 AND id = $2
  AND ciphertext = $3 AND revoked_at IS NULL;
