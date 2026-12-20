package routing

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"go.opentelemetry.io/otel/trace"
)

type Service struct {
	billing *entitlements.Service
	repo    *Repository
}

func NewService(repo *Repository, billing *entitlements.Service) *Service {
	if repo == nil {
		panic("routing: repository is required")
	}
	return &Service{
		repo:    repo,
		billing: billing,
	}
}

func (s *Service) ResolveOutbound(
	ctx context.Context,
	req OutboundRequest,
) (_ OutboundRoute, resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "route_outbound", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	if err := validateOutboundRequest(req); err != nil {
		return OutboundRoute{}, err
	}
	if req.TrunkID == nil {
		return OutboundRoute{}, apperror.NewBadRequest("trunk_id is required for outbound calls")
	}

	if len(req.FallbackTrunkIDs) > 0 {
		if err := s.billing.CheckFailover(ctx, req.OrganizationID); err != nil {
			return OutboundRoute{}, err
		}
	}
	route, err := s.repo.ResolveBYOCOutbound(ctx, req.OrganizationID, *req.TrunkID)
	// Only fall back before dialing, when no healthy route exists.
	for _, id := range req.FallbackTrunkIDs {
		if !errors.Is(err, pgx.ErrNoRows) {
			break
		}
		route, err = s.repo.ResolveBYOCOutbound(ctx, req.OrganizationID, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return OutboundRoute{}, apperror.NewNotFound("no eligible outbound route")
	}
	if err != nil {
		return OutboundRoute{}, apperror.NewInternal("resolve outbound route", err)
	}
	return route, nil
}
