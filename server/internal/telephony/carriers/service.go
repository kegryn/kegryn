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
	return item, writeError(err, "organization not found", "create carrier")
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

func (s *Service) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req UpdateCarrier,
) (sqlc.Carrier, error) {
	name, err := normalizeName(req.Name)
	if err != nil {
		return sqlc.Carrier{}, err
	}

	item, err := s.repo.Update(ctx, organizationID, id, name)
	return item, writeError(err, "carrier not found", "update carrier")
}

func writeError(err error, notFound, action string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound(notFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_carriers_org_name" {
		return apperror.NewConflict("a carrier with this name already exists")
	}
	return apperror.NewInternal(action, err)
}

func (s *Service) Delete(ctx context.Context, organizationID, id uuid.UUID) error {
	err := s.repo.Delete(ctx, organizationID, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "fk_trunks_carrier_scope" {
		return apperror.NewConflict("carrier still has trunks")
	}
	return writeError(err, "carrier not found", "delete carrier")
}
