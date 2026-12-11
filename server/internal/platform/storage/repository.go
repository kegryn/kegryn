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

func (r *Repository) activate(ctx context.Context, row sqlc.StorageIntegration) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if _, err := q.LockStorageOrganization(ctx, sqlc.LockStorageOrganizationParams{
			OrganizationID: row.OrganizationID,
		}); err != nil {
			return err
		}
		if err := q.RetireActiveStorageIntegration(ctx, sqlc.RetireActiveStorageIntegrationParams{
			OrganizationID: row.OrganizationID,
			ID:             row.ID,
		}); err != nil {
			return err
		}
		_, err := q.ActivateStorageIntegration(ctx, sqlc.ActivateStorageIntegrationParams{
			OrganizationID:    row.OrganizationID,
			ID:                row.ID,
			ExpectedUpdatedAt: row.UpdatedAt,
		})
		return err
	})
}
