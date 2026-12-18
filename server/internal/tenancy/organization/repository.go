package organization

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"

	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Repository struct {
	pool    *pgxpool.Pool
	Emails  *email.Service
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries) *Repository {
	return &Repository{pool: pool, queries: queries}
}

func (r *Repository) Create(ctx context.Context, name string) (sqlc.Organization, error) {
	row, err := r.queries.CreateOrganization(
		ctx,
		sqlc.CreateOrganizationParams{Name: name},
	)
	if err != nil {
		return sqlc.Organization{}, err
	}

	return sqlc.Organization(row), nil
}

func (r *Repository) CreateWithOwner(ctx context.Context, name string, userID uuid.UUID) (sqlc.Organization, error) {
	row, err := r.queries.CreateOrganizationWithOwner(ctx, sqlc.CreateOrganizationWithOwnerParams{
		Name:   name,
		UserID: userID,
	})
	if err != nil {
		return sqlc.Organization{}, err
	}
	return sqlc.Organization(row), nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (sqlc.Organization, error) {
	return r.queries.GetOrganizationByID(ctx, sqlc.GetOrganizationByIDParams{ID: id})
}

func (r *Repository) GetMember(
	ctx context.Context,
	arg sqlc.GetOrganizationMemberParams,
) (sqlc.OrganizationMember, error) {
	return r.queries.GetOrganizationMember(ctx, arg)
}

func (r *Repository) Update(ctx context.Context, arg sqlc.UpdateOrganizationParams) (sqlc.Organization, error) {
	return r.queries.UpdateOrganization(ctx, arg)
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if _, err := q.LockOrganizationForDeletion(ctx, sqlc.LockOrganizationForDeletionParams{ID: id}); err != nil {
			return err
		}
		if err := r.Emails.QueueRecipients(
			ctx,
			q,
			sqlc.ListEmailRecipientsParams{OrganizationID: id},
			email.Request{Template: email.TemplateOrganizationDeleted},
		); err != nil {
			return err
		}
		return q.DeleteOrganization(ctx, sqlc.DeleteOrganizationParams{ID: id})
	})
}

func (r *Repository) ListByUserID(ctx context.Context, userID uuid.UUID) ([]sqlc.ListOrganizationsByUserIDRow, error) {
	return r.queries.ListOrganizationsByUserID(ctx, sqlc.ListOrganizationsByUserIDParams{UserID: userID})
}
