package members

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"

	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Repository struct {
	Emails  *email.Service
	pool    *pgxpool.Pool
	policy  *entitlements.Service
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries, policy *entitlements.Service) *Repository {
	return &Repository{queries: queries, pool: pool, policy: policy}
}

func (r *Repository) Add(ctx context.Context, arg sqlc.AddOrganizationMemberParams) (sqlc.OrganizationMember, error) {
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

func (r *Repository) ListByOrganizationID(
	ctx context.Context,
	organizationID uuid.UUID,
) ([]sqlc.OrganizationMember, error) {
	return r.queries.ListMembersByOrganizationID(
		ctx,
		sqlc.ListMembersByOrganizationIDParams{OrganizationID: organizationID},
	)
}

func (r *Repository) UpdateRole(ctx context.Context, arg sqlc.UpdateMemberRoleParams) (sqlc.OrganizationMember, error) {
	var member sqlc.OrganizationMember
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		previous, err := q.LockMemberForRoleChange(
			ctx,
			sqlc.LockMemberForRoleChangeParams{OrganizationID: arg.OrganizationID, UserID: arg.UserID},
		)
		if err != nil {
			return err
		}
		member, err = q.UpdateMemberRole(ctx, arg)
		if err != nil || previous == member.Role {
			return err
		}
		return r.Emails.QueueRecipients(
			ctx,
			q,
			sqlc.ListEmailRecipientsParams{OrganizationID: arg.OrganizationID, UserID: &arg.UserID},
			email.Request{Template: email.TemplateRoleChanged, Data: email.Data{Role: member.Role}},
		)
	})
	return member, err
}

func (r *Repository) Disable(ctx context.Context, arg sqlc.DisableOrganizationMemberParams) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		if err := r.Emails.QueueRecipients(
			ctx,
			q,
			sqlc.ListEmailRecipientsParams{OrganizationID: arg.OrganizationID, UserID: &arg.UserID},
			email.Request{Template: email.TemplateMemberRemoved},
		); err != nil {
			return err
		}
		n, err := q.DisableOrganizationMember(ctx, arg)
		if err == nil && n == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}
