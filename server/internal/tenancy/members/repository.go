package members

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	pool    *pgxpool.Pool
	policy  *entitlements.Service
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries, policy *entitlements.Service) *Repository {
	return &Repository{
		queries: queries,
		pool:    pool,
		policy:  policy,
	}
}

func (r *Repository) Add(
	ctx context.Context,
	arg sqlc.AddOrganizationMemberParams,
) (sqlc.OrganizationMember, error) {
	var member sqlc.OrganizationMember
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Keep membership creation serialized with account deletion.
		q := r.queries.WithTx(tx)
		if _, err := q.LockActiveIdentityUser(
			ctx,
			sqlc.LockActiveIdentityUserParams{ID: arg.UserID},
		); err != nil {
			return err
		}
		if err := r.policy.CheckSeat(ctx, tx, arg.OrganizationID); err != nil {
			return err
		}
		var err error
		member, err = q.AddOrganizationMember(ctx, arg)
		return err
	})
	return member, err
}

func (r *Repository) Get(
	ctx context.Context,
	arg sqlc.GetOrganizationMemberParams,
) (sqlc.OrganizationMember, error) {
	return r.queries.GetOrganizationMember(ctx, arg)
}

func (r *Repository) ListByOrganizationID(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.OrganizationMember, error) {
	return r.queries.ListMembersByOrganizationID(
		ctx,
		sqlc.ListMembersByOrganizationIDParams{
			OrganizationID: organizationID,
			DateFrom:       pgconv.NullableTimestamptz(req.From),
			DateTo:         pgconv.NullableTimestamptz(req.To),
			Role:           req.Role,
			SortKey:        req.SortKey,
			PageLimit:      req.Limit + 1,
			PageOffset:     req.Offset,
		},
	)
}

func (r *Repository) lockRole(ctx context.Context, tx pgx.Tx, org, user uuid.UUID) (string, error) {
	return r.queries.WithTx(tx).LockActiveOrganizationMember(ctx, sqlc.LockActiveOrganizationMemberParams{
		OrganizationID: org,
		UserID:         user,
	})
}
