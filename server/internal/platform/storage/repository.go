package storage

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	db      *pgxpool.Pool
	queries *sqlc.Queries
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db, queries: sqlc.New(db)}
}

func (r *Repository) update(ctx context.Context, params sqlc.UpdateStorageIntegrationParams) (sqlc.StorageIntegration, error) {
	if !params.MakeActive {
		return r.queries.UpdateStorageIntegration(ctx, params)
	}

	var updated sqlc.StorageIntegration
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if _, err := q.LockStorageOrganization(ctx, sqlc.LockStorageOrganizationParams{
			OrganizationID: params.OrganizationID,
		}); err != nil {
			return err
		}
		if err := q.RetireActiveStorageIntegration(ctx, sqlc.RetireActiveStorageIntegrationParams{
			OrganizationID: params.OrganizationID,
			ID:             params.ID,
		}); err != nil {
			return err
		}
		var err error
		updated, err = q.UpdateStorageIntegration(ctx, params)
		return err
	})
	return updated, err
}
