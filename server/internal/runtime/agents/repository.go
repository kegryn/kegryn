package agents

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db      Database
	queries *sqlc.Queries
	cipher  *encryption.Cipher
}

func NewRepository(db Database, queries *sqlc.Queries, cipher *encryption.Cipher) *Repository {
	return &Repository{db: db, queries: queries, cipher: cipher}
}

func (r *Repository) GetVersion(ctx context.Context, org, id uuid.UUID) (sqlc.ConfiguredAgentVersion, error) {
	return r.queries.GetAgentVersion(ctx, sqlc.GetAgentVersionParams{OrganizationID: org, ID: id})
}

func credentialScope(org, id uuid.UUID, provider string) string {
	return "runtime/" + org.String() + "/" + provider + "/" + id.String()
}

// Resolve only managed references. Older published versions use mounted worker secrets.
func (r *Repository) Resolve(ctx context.Context, org uuid.UUID, ref ModelReference) (string, error) {
	if ref.CredentialID == "" {
		return "", nil
	}
	id, err := uuid.Parse(ref.CredentialID)
	if err != nil {
		return "", apperror.NewBadRequest("invalid credential reference")
	}
	encrypted, err := r.queries.GetProviderCredential(
		ctx,
		sqlc.GetProviderCredentialParams{OrganizationID: org, ID: id, Provider: ref.Provider},
	)
	if err != nil {
		return "", err
	}
	return r.cipher.DecryptForScope(credentialScope(org, id, ref.Provider), encrypted)
}

// Take a per-agent lock before the MAX(version) query takes its snapshot.
func (r *Repository) publish(
	ctx context.Context,
	params sqlc.CreateAgentVersionParams,
	models ModelConfiguration,
) (sqlc.ConfiguredAgentVersion, error) {
	var version sqlc.ConfiguredAgentVersion
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return version, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	_, err = q.LockAgentForPublish(
		ctx,
		sqlc.LockAgentForPublishParams{OrganizationID: params.OrganizationID, ID: params.AgentID},
	)
	if err != nil {
		return version, err
	}
	created, err := q.CreateAgentVersion(ctx, params)
	if err != nil {
		return version, err
	}
	for _, stage := range []struct {
		role string
		ref  ModelReference
	}{
		{"stt", models.STT},
		{"llm", models.LLM},
		{"tts", models.TTS},
	} {
		id, err := uuid.Parse(stage.ref.CredentialID)
		if err != nil || id == uuid.Nil {
			return version, apperror.NewBadRequest("credential_id must be a UUID")
		}
		_, err = q.CreateProviderBinding(ctx, sqlc.CreateProviderBindingParams{
			OrganizationID: params.OrganizationID,
			AgentVersionID: created.ID,
			Role:           stage.role,
			Model:          stage.ref.Model,
			Provider:       stage.ref.Provider,
			CredentialID:   id,
		})
		if err != nil {
			return version, err
		}
	}
	version, err = q.GetAgentVersion(
		ctx,
		sqlc.GetAgentVersionParams{OrganizationID: params.OrganizationID, ID: created.ID},
	)
	if err != nil {
		return version, err
	}
	return version, tx.Commit(ctx)
}
