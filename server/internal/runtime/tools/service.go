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
	row, err := s.repository.permission(ctx, org, agent)
	if err != nil {
		return nil, agentError(err)
	}
	var ttl *int32
	if row.TtlSeconds != 0 {
		ttl = &row.TtlSeconds
	}
	return []Permission{
		{Name: CallStatus, Operation: "read", Enabled: row.AllowCallStatus, TokenTTLSeconds: ttl},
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
	var ttl int32
	if req.TokenTTLSeconds != nil {
		ttl = *req.TokenTTLSeconds
		if !*req.Enabled || ttl < 1 || ttl > 9 {
			return apperror.NewBadRequest("custom token TTL requires an enabled tool and must be 1 to 9 seconds")
		}
	}
	if *req.Enabled {
		if err := s.policy.CheckToolAccess(ctx, org, ttl != 0); err != nil {
			return err
		}
	}
	return agentError(s.repository.set(ctx, org, agent, *req.Enabled, ttl))
}

func agentError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("agent not found")
	}
	return err
}
