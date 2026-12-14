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
	policy  Policy
}

func NewService(repo *Repository, policy Policy, billing *entitlements.Service) *Service {
	if repo == nil {
		panic("routing: repository is required")
	}
	if policy == nil {
		policy = DefaultPolicy{}
	}
	return &Service{repo: repo, policy: policy, billing: billing}
}

// ResolveInbound revalidates the DID-derived organization, application, and
// trunk tuple before the call domain admits or persists an inbound call.
func (s *Service) ResolveInbound(
	ctx context.Context,
	req InboundRequest,
) (_ InboundDecision, resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "route_inbound", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	req = normalizeInboundRequest(req)
	if err := s.policy.ValidateInbound(req); err != nil {
		return InboundDecision{}, err
	}

	inbound, err := s.repo.GetInboundContext(ctx, req)
	if errors.Is(err, pgx.ErrNoRows) {
		return InboundDecision{}, apperror.NewNotFound("no eligible inbound route")
	}
	if err != nil {
		return InboundDecision{}, apperror.NewInternal("resolve inbound route", err)
	}

	return InboundDecision{
		OrganizationID: req.OrganizationID,
		PhoneNumberID:  req.PhoneNumberID,
		TrunkID:        req.TrunkID,
		CalledNumber:   req.CalledNumber,
		Limits:         inbound.Limits,
	}, nil
}

func (s *Service) ResolveOutbound(
	ctx context.Context,
	req OutboundRequest,
) (_ OutboundDecision, resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "route_outbound", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	req = normalizeOutboundRequest(req)
	if err := validateOutboundRequest(req); err != nil {
		return OutboundDecision{}, err
	}
	if req.TrunkID == nil {
		return OutboundDecision{}, apperror.NewBadRequest("trunk_id is required for outbound calls")
	}

	if len(req.FallbackTrunkIDs) > 0 {
		if err := s.billing.CheckFailover(ctx, req.OrganizationID); err != nil {
			return OutboundDecision{}, err
		}
	}
	routes, err := s.repo.ResolveBYOCOutbound(ctx, req.OrganizationID, *req.TrunkID)
	// Only fall back before dialing, when no healthy route exists.
	for _, id := range req.FallbackTrunkIDs {
		if !errors.Is(err, pgx.ErrNoRows) {
			break
		}
		routes, err = s.repo.ResolveBYOCOutbound(ctx, req.OrganizationID, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return OutboundDecision{}, apperror.NewNotFound("no eligible outbound route")
	}
	if err != nil {
		return OutboundDecision{}, apperror.NewInternal("resolve outbound route", err)
	}
	return OutboundDecision{Routes: routes}, nil
}
