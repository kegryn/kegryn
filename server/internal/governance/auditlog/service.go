package auditlog

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/billing/entitlements"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo   *Repository
	policy *entitlements.Service
}

func NewService(repo *Repository, policy *entitlements.Service) *Service {
	return &Service{
		repo:   repo,
		policy: policy,
	}
}

func (s *Service) Export(ctx context.Context, org uuid.UUID, req ListRequest) ([]Event, error) {
	if err := s.policy.CheckAuditExport(ctx, org); err != nil {
		return nil, err
	}
	return s.List(ctx, org, req)
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID, req ListRequest) ([]Event, error) {
	if err := validateFilters(req); err != nil {
		return nil, err
	}

	if organizationID == uuid.Nil {
		return nil, apperror.NewBadRequest("organization id is required")
	}
	if req.Limit < 1 || req.Limit > 100 {
		return nil, apperror.NewBadRequest("limit must be between 1 and 100")
	}
	if req.Offset < 0 {
		return nil, apperror.NewBadRequest("offset cannot be negative")
	}
	items, err := s.repo.List(ctx, organizationID, req)
	if err != nil {
		return nil, apperror.NewInternal("list audit events", err)
	}
	return items, nil
}
