package retention

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	limits *entitlements.Service
	repo   *Repository
}

func NewService(repo *Repository, limits *entitlements.Service) *Service {
	return &Service{
		limits: limits,
		repo:   repo,
	}
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID) ([]Policy, error) {
	if organizationID == uuid.Nil {
		return nil, apperror.NewBadRequest("organization_id is required")
	}
	values, err := s.repo.List(ctx, organizationID)
	if err != nil {
		return nil, apperror.NewInternal("list retention policies", err)
	}
	return values, nil
}

func (s *Service) Upsert(
	ctx context.Context,
	organizationID uuid.UUID,
	resource string,
	req UpsertRequest,
) (Policy, error) {
	if organizationID == uuid.Nil {
		return Policy{}, apperror.NewBadRequest("organization_id is required")
	}
	if err := validateResource(resource); err != nil {
		return Policy{}, err
	}
	if err := validateUpsert(req); err != nil {
		return Policy{}, err
	}
	if resource == ResourceConversations && req.Enabled {
		window, err := s.limits.MaxLogWindow(ctx, organizationID)
		if err != nil {
			return Policy{}, err
		}
		if window > 0 && time.Duration(req.RetentionDays)*24*time.Hour > window {
			return Policy{}, apperror.NewForbidden("retention exceeds the plan limit")
		}
	}
	value, err := s.repo.Upsert(ctx, organizationID, resource, req)
	if err != nil {
		return Policy{}, apperror.NewInternal("upsert retention policy", err)
	}
	return value, nil
}

func (s *Service) Delete(ctx context.Context, organizationID uuid.UUID, resource string) error {
	if organizationID == uuid.Nil {
		return apperror.NewBadRequest("organization_id is required")
	}
	if err := validateResource(resource); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, organizationID, resource); err != nil {
		return apperror.NewInternal("delete retention policy", err)
	}
	return nil
}
