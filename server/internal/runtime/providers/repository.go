package providers

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(q *sqlc.Queries) *Repository {
	return &Repository{queries: q}
}

func (r *Repository) create(
	ctx context.Context,
	params sqlc.CreateProviderCredentialParams,
) (sqlc.CreateProviderCredentialRow, error) {
	return r.queries.CreateProviderCredential(ctx, params)
}

func (r *Repository) list(ctx context.Context, org uuid.UUID) ([]sqlc.ListProviderCredentialsRow, error) {
	return r.queries.ListProviderCredentials(ctx, sqlc.ListProviderCredentialsParams{OrganizationID: org})
}

func (r *Repository) revoke(ctx context.Context, org, id uuid.UUID) error {
	_, err := r.queries.RevokeProviderCredential(
		ctx,
		sqlc.RevokeProviderCredentialParams{
			OrganizationID: org,
			ID:             id,
		},
	)
	return err
}

func (r *Repository) encrypted(ctx context.Context, org, id uuid.UUID, provider string) (string, error) {
	return r.queries.GetProviderCredential(
		ctx,
		sqlc.GetProviderCredentialParams{
			OrganizationID: org,
			ID:             id,
			Provider:       provider,
		},
	)
}

// BindVersion uses the agent publication transaction for all three roles.
func BindVersion(
	ctx context.Context,
	q *sqlc.Queries,
	org, versionID uuid.UUID,
	models ModelConfiguration,
) error {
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
			return apperror.NewBadRequest("credential_id must be a UUID")
		}
		_, err = q.CreateProviderBinding(ctx, sqlc.CreateProviderBindingParams{
			OrganizationID: org,
			AgentVersionID: versionID,
			Role:           stage.role,
			Model:          stage.ref.Model,
			Provider:       stage.ref.Provider,
			CredentialID:   id,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
