package carriers

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateCarrier,
) (sqlc.Carrier, error) {
	name, err := normalizeName(req.Name)
	if err != nil {
		return sqlc.Carrier{}, err
	}
	item, err := s.repo.Create(ctx, organizationID, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Carrier{}, apperror.NewNotFound("organization not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_carriers_org_name" {
		return sqlc.Carrier{}, apperror.NewConflict("a carrier with this name already exists")
	}
	if err != nil {
		return sqlc.Carrier{}, apperror.NewInternal("create carrier", err)
	}
	return item, nil
}

func (s *Service) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Carrier, error) {
	item, err := s.repo.Get(ctx, organizationID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Carrier{}, apperror.NewNotFound("carrier not found")
	}
	if err != nil {
		return sqlc.Carrier{}, apperror.NewInternal("get carrier", err)
	}
	return item, nil
}
