package members

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	pool    *pgxpool.Pool
	policy  *entitlements.Policy
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries, policy *entitlements.Policy) *Repository {
	return &Repository{queries: queries, pool: pool, policy: policy}
}

func (r *Repository) Add(ctx context.Context, arg sqlc.AddOrganizationMemberParams) (sqlc.OrganizationMember, error) {
	if !r.policy.Enabled() {
		return r.queries.AddOrganizationMember(ctx, arg)
	}
	var member sqlc.OrganizationMember
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := r.policy.CheckSeat(ctx, tx, arg.OrganizationID); err != nil {
			return err
		}
		var err error
		member, err = r.queries.WithTx(tx).AddOrganizationMember(ctx, arg)
		return err
	})
	return member, err
}

func (r *Repository) Get(ctx context.Context, arg sqlc.GetOrganizationMemberParams) (sqlc.OrganizationMember, error) {
	return r.queries.GetOrganizationMember(ctx, arg)
}

func (r *Repository) ListByOrganizationID(ctx context.Context, organizationID uuid.UUID) ([]sqlc.OrganizationMember, error) {
	return r.queries.ListMembersByOrganizationID(ctx, sqlc.ListMembersByOrganizationIDParams{OrganizationID: organizationID})
}

func (r *Repository) UpdateRole(ctx context.Context, arg sqlc.UpdateMemberRoleParams) (sqlc.OrganizationMember, error) {
	return r.queries.UpdateMemberRole(ctx, arg)
}

func (r *Repository) Disable(ctx context.Context, arg sqlc.DisableOrganizationMemberParams) error {
	return r.queries.DisableOrganizationMember(ctx, arg)
}
