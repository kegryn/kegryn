package credentials

import (
	"context"
	"encoding/json"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries) *Repository {
	return &Repository{
		pool:    pool,
		queries: queries,
	}
}

func (r *Repository) create(
	ctx context.Context,
	tx pgx.Tx,
	input CreateInput,
	tokenHash, tokenPrefix string,
) (sqlc.OrganizationToken, error) {
	scopes, err := json.Marshal(input.Scopes)
	if err != nil {
		return sqlc.OrganizationToken{}, err
	}

	return sqlc.New(tx).CreateOrganizationToken(ctx, sqlc.CreateOrganizationTokenParams{
		OrganizationID: input.OrganizationID,
		CreatedBy:      &input.CreatedBy,
		Name:           input.Name,
		Description:    input.Description,
		TokenHash:      tokenHash,
		TokenPrefix:    tokenPrefix,
		Scopes:         scopes,
		ExpiresAt:      pgconv.NullableTimestamptz(input.ExpiresAt),
	})
}

func (r *Repository) GetByID(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.OrganizationToken, error) {
	return r.queries.GetOrganizationTokenByID(ctx, sqlc.GetOrganizationTokenByIDParams{
		ID:             id,
		OrganizationID: organizationID,
	})
}

func (r *Repository) GetByTokenHash(ctx context.Context, tokenHash string) (sqlc.OrganizationToken, error) {
	return r.queries.GetOrganizationTokenByTokenHash(
		ctx,
		sqlc.GetOrganizationTokenByTokenHashParams{TokenHash: tokenHash},
	)
}

func (r *Repository) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.ListOrganizationTokensByOrganizationIDRow, error) {
	return r.queries.ListOrganizationTokensByOrganizationID(
		ctx,
		sqlc.ListOrganizationTokensByOrganizationIDParams{
			OrganizationID: organizationID,
			DateFrom:       pgconv.NullableTimestamptz(req.From),
			DateTo:         pgconv.NullableTimestamptz(req.To),
			Disabled:       req.Disabled,
			SortKey:        req.SortKey,
			PageLimit:      req.Limit + 1,
			PageOffset:     req.Offset,
			Search:         req.Search,
		},
	)
}

func (r *Repository) Update(
	ctx context.Context,
	input UpdateInput,
	actorID uuid.UUID,
) (sqlc.OrganizationToken, error) {
	var scopes []byte
	if input.Scopes != nil {
		var err error
		scopes, err = json.Marshal(*input.Scopes)
		if err != nil {
			return sqlc.OrganizationToken{}, err
		}
	}

	return r.queries.UpdateOrganizationToken(ctx, sqlc.UpdateOrganizationTokenParams{
		ID:             input.ID,
		OrganizationID: input.OrganizationID,
		ActorUserID:    actorID,
		Name:           input.Name,
		Description:    input.Description,
		Scopes:         scopes,
		ExpiresAt:      pgconv.NullableTimestamptz(input.ExpiresAt),
	})
}

func (r *Repository) Touch(ctx context.Context, id uuid.UUID, ip netip.Addr) error {
	return r.queries.TouchOrganizationToken(ctx, sqlc.TouchOrganizationTokenParams{
		ID:         id,
		LastUsedIp: &ip,
	})
}
