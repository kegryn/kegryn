package providers

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db      Database
	queries *sqlc.Queries
}

func NewRepository(db Database, queries *sqlc.Queries) *Repository {
	return &Repository{
		db:      db,
		queries: queries,
	}
}

func (r *Repository) create(
	ctx context.Context,
	params sqlc.CreateProviderCredentialParams,
) (sqlc.CreateProviderCredentialRow, error) {
	return r.queries.CreateProviderCredential(ctx, params)
}

func (r *Repository) list(
	ctx context.Context,
	org uuid.UUID,
	req ListRequest,
) ([]sqlc.ListProviderCredentialsRow, error) {
	return r.queries.ListProviderCredentials(ctx, sqlc.ListProviderCredentialsParams{
		OrganizationID: org,
		DateFrom:       pgconv.NullableTimestamptz(req.From),
		DateTo:         pgconv.NullableTimestamptz(req.To),
		Provider:       req.Provider,
		SortKey:        req.SortKey,
		PageLimit:      req.Limit + 1,
		PageOffset:     req.Offset,
		Search:         req.Search,
	})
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

// BindAgent uses the agent save transaction for all three roles.
func BindAgent(
	ctx context.Context,
	q *sqlc.Queries,
	org, agentID uuid.UUID,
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
		_, err = q.UpsertProviderBinding(ctx, sqlc.UpsertProviderBindingParams{
			OrganizationID:     org,
			AgentID:            agentID,
			Role:               stage.role,
			Model:              stage.ref.Model,
			Provider:           stage.ref.Provider,
			CredentialID:       id,
			VerifiedCiphertext: stage.ref.verifiedCiphertext,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NewConflict("credential changed during verification")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) active(
	ctx context.Context,
	org, id uuid.UUID,
) (sqlc.GetActiveProviderCredentialRow, error) {
	row, err := r.queries.GetActiveProviderCredential(
		ctx,
		sqlc.GetActiveProviderCredentialParams{
			OrganizationID: org,
			ID:             id,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, apperror.NewNotFound("active credential not found")
	}
	return row, err
}

func (r *Repository) models(ctx context.Context, org, id uuid.UUID) ([]sqlc.ListCredentialModelsRow, error) {
	return r.queries.ListCredentialModels(
		ctx,
		sqlc.ListCredentialModelsParams{
			OrganizationID: org,
			CredentialID:   id,
		},
	)
}

// The update locks the credential against binding changes. Re-read the model
// set after acquiring that lock so a concurrent save cannot bypass verification.
func (r *Repository) rotate(
	ctx context.Context,
	params sqlc.RotateProviderCredentialParams,
	verified []sqlc.ListCredentialModelsRow,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	if _, err = q.RotateProviderCredential(ctx, params); errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewConflict("credential changed during verification")
	} else if err != nil {
		return err
	}
	current, err := q.ListCredentialModels(
		ctx,
		sqlc.ListCredentialModelsParams{
			OrganizationID: params.OrganizationID,
			CredentialID:   params.ID,
		},
	)
	if err != nil {
		return err
	}
	if !slices.Equal(current, verified) {
		return apperror.NewConflict("model bindings changed during verification")
	}
	return tx.Commit(ctx)
}

func (r *Repository) invalidate(ctx context.Context, org, id uuid.UUID, ciphertext string) error {
	n, err := r.queries.InvalidateProviderCredential(ctx, sqlc.InvalidateProviderCredentialParams{
		OrganizationID: org,
		ID:             id,
		Ciphertext:     ciphertext,
	})
	if err == nil && n == 0 {
		return apperror.NewConflict("credential changed during verification")
	}
	return err
}
