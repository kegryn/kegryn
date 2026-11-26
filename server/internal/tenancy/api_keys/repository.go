package api_keys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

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

func (r *Repository) Create(ctx context.Context, principal auth.Principal, tenantID uuid.UUID, input CreateInput, prefix, hash string) (APIKey, error) {
	expiresAt := pgtype.Timestamptz{}
	if input.ExpiresAt != nil {
		expiresAt = pgtype.Timestamptz{Time: *input.ExpiresAt, Valid: true}
	}
	row, err := r.queries.CreateTenantAPIKey(ctx, sqlc.CreateTenantAPIKeyParams{
		TenantID: tenantID, IdentityIssuer: principal.Issuer, IdentitySubject: principal.Subject,
		Name: input.Name, KeyPrefix: prefix, KeyHash: hash, ExpiresAt: expiresAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, fmt.Errorf("api key: create: %w", err)
	}
	return mapAPIKey(row.ID, row.TenantID, row.Name, row.KeyPrefix, row.LastUsedAt, row.ExpiresAt, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) List(ctx context.Context, principal auth.Principal, tenantID uuid.UUID) ([]APIKey, error) {
	rows, err := r.queries.ListTenantAPIKeys(ctx, sqlc.ListTenantAPIKeysParams{
		TenantID: tenantID, IdentityIssuer: principal.Issuer, IdentitySubject: principal.Subject,
	})
	if err != nil {
		return nil, fmt.Errorf("api key: list: %w", err)
	}
	keys := make([]APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, mapAPIKey(row.ID, row.TenantID, row.Name, row.KeyPrefix, row.LastUsedAt, row.ExpiresAt, row.CreatedAt, row.UpdatedAt))
	}
	return keys, nil
}

func (r *Repository) Revoke(ctx context.Context, principal auth.Principal, tenantID, id uuid.UUID) error {
	count, err := r.queries.DeleteTenantAPIKey(ctx, sqlc.DeleteTenantAPIKeyParams{
		ID: id, TenantID: tenantID, IdentityIssuer: principal.Issuer, IdentitySubject: principal.Subject,
	})
	if err != nil {
		return fmt.Errorf("api key: revoke: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) TouchLastUsed(ctx context.Context, id uuid.UUID) error {
	return r.queries.TouchTenantAPIKeyLastUsed(ctx, sqlc.TouchTenantAPIKeyLastUsedParams{ID: id})
}

func (r *Repository) GetActiveByHash(ctx context.Context, hash string) (APIKey, error) {
	row, err := r.queries.GetActiveTenantAPIKeyByHash(ctx, sqlc.GetActiveTenantAPIKeyByHashParams{KeyHash: hash})
	if errors.Is(err, pgx.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, fmt.Errorf("api key: authenticate: %w", err)
	}
	return mapAPIKey(row.ID, row.TenantID, row.Name, row.KeyPrefix, row.LastUsedAt, row.ExpiresAt, row.CreatedAt, row.UpdatedAt), nil
}

func mapAPIKey(id, tenantID uuid.UUID, name, prefix string, lastUsed, expires, created, updated pgtype.Timestamptz) APIKey {
	return APIKey{
		ID: id, TenantID: tenantID, Name: name, KeyPrefix: prefix,
		LastUsedAt: nullableTime(lastUsed), ExpiresAt: nullableTime(expires),
		CreatedAt: created.Time, UpdatedAt: updated.Time,
	}
}

func nullableTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}
