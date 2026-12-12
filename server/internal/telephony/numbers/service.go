package numbers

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

func NewService(repository *Repository) *Service {
	return &Service{repo: repository}
}

func (s *Service) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateRequest,
) (sqlc.PhoneNumber, error) {
	if err := validateOrganization(organizationID); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	if err := normalizeCreate(&req); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	row, err := s.repo.Create(ctx, organizationID, req)
	return row, writeError(err)
}

func (s *Service) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.PhoneNumber, error) {
	if err := validateFilters(req); err != nil {
		return nil, err
	}

	if err := validateOrganization(organizationID); err != nil {
		return nil, err
	}
	rows, err := s.repo.List(ctx, organizationID, req)
	if err != nil {
		return nil, apperror.NewInternal("list numbers", err)
	}
	return rows, nil
}

func (s *Service) Get(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.PhoneNumber, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	row, err := s.repo.Get(ctx, organizationID, id)
	return row, readError(err)
}

func (s *Service) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req UpdateRequest,
) (sqlc.PhoneNumber, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	if err := validateUpdate(req); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	row, err := s.repo.Update(ctx, organizationID, id, req)
	return row, writeError(err)
}

func (s *Service) SetTrunk(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req SetTrunkRequest,
) (sqlc.PhoneNumber, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.PhoneNumber{}, err
	}
	if req.TrunkID == uuid.Nil {
		return sqlc.PhoneNumber{}, apperror.NewBadRequest(
			"trunk_id is required",
		)
	}
	row, err := s.repo.SetTrunk(
		ctx,
		organizationID,
		id,
		req.TrunkID,
	)
	return row, writeError(err)
}

func (s *Service) Delete(
	ctx context.Context,
	organizationID, id uuid.UUID,
) error {
	if _, err := s.Get(ctx, organizationID, id); err != nil {
		return err
	}
	_, err := s.repo.Release(ctx, organizationID, id)
	return writeError(err)
}

func readError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("number not found")
	}
	return apperror.NewInternal("get number", err)
}

func writeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("number or trunk not found")
	}

	var dbError *pgconn.PgError
	if errors.As(err, &dbError) {
		switch dbError.Code {
		case "23505":
			return apperror.NewConflict("number already exists")
		case "23503", "23514", "23502":
			return apperror.NewBadRequest("number or trunk is invalid")
		}
	}
	return apperror.NewInternal("update number", err)
}

func (s *Service) GetAgent(ctx context.Context, org, id uuid.UUID) (sqlc.InboundVoiceVersion, error) {
	row, err := s.repo.GetAgent(ctx, org, id)
	return row, assignmentError(err)
}

func (s *Service) SetAgent(ctx context.Context, org, id uuid.UUID, req SetAgentRequest) (sqlc.InboundVoiceVersion, error) {
	if req.AgentVersionID == uuid.Nil {
		return sqlc.InboundVoiceVersion{}, apperror.NewBadRequest("agent version required")
	}
	row, err := s.repo.SetAgent(ctx, org, id, req.AgentVersionID)
	return row, assignmentError(err)
}

func (s *Service) RemoveAgent(ctx context.Context, org, id uuid.UUID) error {
	return assignmentError(s.repo.RemoveAgent(ctx, org, id))
}

func assignmentError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("number or agent assignment unavailable")
	}
	return err
}
