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

func (r *Repository) Create(
	ctx context.Context,
	input CreateInput,
	tokenHash, tokenPrefix string,
) (sqlc.OrganizationToken, error) {
	scopes, err := json.Marshal(input.Scopes)
	if err != nil {
		return sqlc.OrganizationToken{}, err
	}

	var token sqlc.OrganizationToken
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		var err error
		token, err = q.CreateOrganizationToken(ctx, sqlc.CreateOrganizationTokenParams{
			OrganizationID: input.OrganizationID,
			CreatedBy:      &input.CreatedBy,
			Name:           input.Name,
			Description:    input.Description,
			TokenHash:      tokenHash,
			TokenPrefix:    tokenPrefix,
			Scopes:         scopes,
			ExpiresAt:      pgconv.NullableTimestamptz(input.ExpiresAt),
		})
		if err != nil {
			return err
		}
		return r.publishTokenEvent(ctx, tx, input.OrganizationID, "An organization API token was created.")
	})
	return token, err
}

func (r *Repository) GetByID(ctx context.Context, organizationID, id uuid.UUID) (sqlc.OrganizationToken, error) {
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
) ([]sqlc.ListOrganizationTokensByOrganizationIDRow, error) {
	return r.queries.ListOrganizationTokensByOrganizationID(
		ctx,
		sqlc.ListOrganizationTokensByOrganizationIDParams{OrganizationID: organizationID},
	)
}

func (r *Repository) Update(ctx context.Context, input UpdateInput, actorID uuid.UUID) (sqlc.OrganizationToken, error) {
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

func (r *Repository) Disable(ctx context.Context, organizationID, id, actorID uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		n, err := q.DisableOrganizationToken(ctx, sqlc.DisableOrganizationTokenParams{
			ID:             id,
			OrganizationID: organizationID,
			ActorUserID:    actorID,
		})
		if err != nil || n == 0 {
			return err
		}
		return r.publishTokenEvent(ctx, tx, organizationID, "An organization API token was disabled.")
	})
}

func (r *Repository) Touch(ctx context.Context, id uuid.UUID, ip netip.Addr) error {
	return r.queries.TouchOrganizationToken(ctx, sqlc.TouchOrganizationTokenParams{
		ID:         id,
		LastUsedIp: &ip,
	})
}
