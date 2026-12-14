package tools

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repository *Repository
	policy     *entitlements.Service
}

func NewService(repository *Repository, policy *entitlements.Service) *Service {
	return &Service{repository: repository, policy: policy}
}

func (s *Service) List(ctx context.Context, org, agent uuid.UUID) ([]Permission, error) {
	enabled, err := s.repository.enabled(ctx, org, agent)
	if err != nil {
		return nil, agentError(err)
	}
	return []Permission{
		{Name: CallStatus, Operation: "read", Enabled: enabled},
	}, nil
}

func (s *Service) Set(
	ctx context.Context,
	org, agent uuid.UUID,
	name string,
	req SetPermissionRequest,
) error {
	if name != CallStatus {
		return apperror.NewBadRequest("unsupported agent tool")
	}
	if req.Enabled == nil {
		return apperror.NewBadRequest("enabled is required")
	}
	if *req.Enabled {
		if err := s.policy.CheckToolAccess(ctx, org); err != nil {
			return err
		}
	}
	return agentError(s.repository.set(ctx, org, agent, *req.Enabled))
}

func agentError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("agent not found")
	}
	return err
}
