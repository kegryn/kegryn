package members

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

func (r *Repository) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]Member, error) {
	if r == nil || r.queries == nil {
		return nil, ErrUnavailable
	}

	rows, err := r.queries.ListTenantMembers(ctx, sqlc.ListTenantMembersParams{
		TenantID:        tenantID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("list tenant members: %w", err)
	}

	members := make([]Member, 0, len(rows))
	for _, row := range rows {
		members = append(members, mapMember(row))
	}

	return members, nil
}

func (r *Repository) Get(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
) (Member, error) {
	if r == nil || r.queries == nil {
		return Member{}, ErrUnavailable
	}

	row, err := r.queries.GetTenantMember(ctx, sqlc.GetTenantMemberParams{
		TenantID:        tenantID,
		UserID:          userID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, fmt.Errorf("get tenant member: %w", err)
	}

	return mapMember(row), nil
}

func (r *Repository) UpdateRole(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
	input UpdateRoleInput,
) (Member, error) {
	if r == nil || r.queries == nil {
		return Member{}, ErrUnavailable
	}

	row, err := r.queries.UpdateTenantMember(ctx, sqlc.UpdateTenantMemberParams{
		TenantID:        tenantID,
		UserID:          userID,
		Role:            string(input.Role),
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, fmt.Errorf("update tenant member role: %w", err)
	}

	return mapMember(row), nil
}

func (r *Repository) Remove(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
) error {
	if r == nil || r.queries == nil {
		return ErrUnavailable
	}

	count, err := r.queries.DeleteTenantMember(ctx, sqlc.DeleteTenantMemberParams{
		TenantID:        tenantID,
		UserID:          userID,
		IdentityIssuer:  principal.Issuer,
		IdentitySubject: principal.Subject,
	})
	if err != nil {
		return fmt.Errorf("remove tenant member: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}

	return nil
}

func mapMember(row sqlc.TenantMember) Member {
	return Member{
		TenantID:  row.TenantID,
		UserID:    row.UserID,
		Role:      Role(row.Role),
		CreatedAt: pgconv.TimestamptzToTime(row.CreatedAt),
		UpdatedAt: pgconv.TimestamptzToTime(row.UpdatedAt),
	}
}
