package api_keys

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	if queries == nil {
		return nil
	}

	return &Repository{queries: queries}
}

func (r *Repository) Create(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	input CreateInput,
	prefix string,
	hash string,
) (APIKey, error) {
	row, err := r.queries.CreateAPIKey(ctx, sqlc.CreateAPIKeyParams{
		TenantID:        tenantID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
		Name:            input.Name,
		KeyPrefix:       prefix,
		KeyHash:         hash,
		ExpiresAt:       pgconv.NullableTimestamptz(input.ExpiresAt),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, fmt.Errorf("create API key: %w", err)
	}

	return mapAPIKey(row), nil
}

func (r *Repository) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]APIKey, error) {
	rows, err := r.queries.ListAPIKeys(ctx, sqlc.ListAPIKeysParams{
		TenantID:        tenantID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if err != nil {
		return nil, fmt.Errorf("list API keys: %w", err)
	}

	keys := make([]APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, mapAPIKey(row))
	}

	return keys, nil
}

func (r *Repository) Revoke(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	id uuid.UUID,
) error {
	count, err := r.queries.DeleteAPIKey(ctx, sqlc.DeleteAPIKeyParams{
		ID:              id,
		TenantID:        tenantID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if err != nil {
		return fmt.Errorf("revoke API key: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *Repository) TouchLastUsed(ctx context.Context, id uuid.UUID) error {
	if err := r.queries.TouchAPIKeyLastUsed(
		ctx,
		sqlc.TouchAPIKeyLastUsedParams{ID: id},
	); err != nil {
		return fmt.Errorf("update API key last-used time: %w", err)
	}

	return nil
}

func (r *Repository) GetActiveByHash(ctx context.Context, hash string) (APIKey, error) {
	row, err := r.queries.GetActiveAPIKeyByHash(
		ctx,
		sqlc.GetActiveAPIKeyByHashParams{KeyHash: hash},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, fmt.Errorf("authenticate API key: %w", err)
	}

	return mapAPIKey(row), nil
}

func mapAPIKey(row sqlc.APIKey) APIKey {
	return APIKey{
		ID:         row.ID,
		TenantID:   row.TenantID,
		Name:       row.Name,
		KeyPrefix:  row.KeyPrefix,
		LastUsedAt: pgconv.TimestamptzToTimePtr(row.LastUsedAt),
		ExpiresAt:  pgconv.TimestamptzToTimePtr(row.ExpiresAt),
		CreatedAt:  pgconv.TimestamptzToTime(row.CreatedAt),
		UpdatedAt:  pgconv.TimestamptzToTime(row.UpdatedAt),
	}
}
