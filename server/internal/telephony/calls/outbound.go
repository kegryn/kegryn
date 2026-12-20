package calls

import (
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/telephony/routing"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"go.opentelemetry.io/otel/trace"
)

func (s *Service) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateRequest,
) (_ sqlc.Call, resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "originate", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	if err := validateOrganizationID(organizationID); err != nil {
		return sqlc.Call{}, err
	}

	req, err := normalizeCreateRequest(req)
	if err != nil {
		return sqlc.Call{}, err
	}

	routeRequest := routing.OutboundRequest{
		OrganizationID:   organizationID,
		TrunkID:          req.TrunkID,
		Destination:      req.ToURI,
		FallbackTrunkIDs: req.FallbackTrunkIDs,
	}
	// Resolve paid routing before creating a call so a denied request leaves no record.
	var decision routing.OutboundDecision
	if len(req.FallbackTrunkIDs) > 0 {
		decision, err = s.router.ResolveOutbound(ctx, routeRequest)
		if err != nil {
			return sqlc.Call{}, err
		}
	}

	sipCallID := uuid.NewString() + "@kegryn.invalid"
	req.SIPCallID = &sipCallID

	call, err := s.repo.Create(ctx, organizationID, req)
	if err != nil {
		return sqlc.Call{}, apperror.NewInternal("create call", err)
	}

	// Keep the existing failure history for ordinary single-trunk calls.
	if len(req.FallbackTrunkIDs) == 0 {
		decision, err = s.router.ResolveOutbound(ctx, routeRequest)
	}
	route, ok := decision.Primary()
	if err != nil || !ok {
		reason := "route_resolution_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		if err == nil {
			err = apperror.NewNotFound("no eligible outbound route")
		}
		return sqlc.Call{}, err
	}

	trunkID := route.TrunkID
	endpointID := route.TrunkEndpointID
	_, err = s.repo.SetRouteAttribution(ctx, organizationID, call.ID, RouteAttribution{
		TrunkID:         &trunkID,
		TrunkEndpointID: &endpointID,
	})
	if err != nil {
		return sqlc.Call{}, apperror.NewInternal("set outbound route attribution", err)
	}

	addresses, err := s.egressPolicy.ResolveHost(ctx, route.Host)
	if err != nil || len(addresses) == 0 {
		reason := "trunk_resolution_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		if err == nil {
			err = fmt.Errorf("trunk endpoint resolved to no addresses")
		}
		return sqlc.Call{}, apperror.NewBadRequest(fmt.Sprintf("resolve SIP trunk endpoint: %v", err))
	}

	_, err = s.repo.queries.CommitOutboundTraffic(ctx, sqlc.CommitOutboundTrafficParams{
		OrganizationID: organizationID, ID: call.ID,
	})
	if err != nil {
		reason := "traffic_admission_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		if admission.TrafficDenied(err) {
			return sqlc.Call{}, apperror.NewForbidden("traffic limit reached")
		}
		return sqlc.Call{}, apperror.NewServiceUnavailable("authorize outbound traffic", err)
	}

	_, err = s.opensips.Originate(ctx, opensipsintegration.OriginateRequest{
		CallID:          call.ID,
		SIPCallID:       sipCallID,
		TrunkID:         route.TrunkID,
		TrunkEndpointID: route.TrunkEndpointID,
		Destination:     req.ToURI,
		CallerID:        req.FromURI,
		EndpointHost:    route.Host,
		EndpointPort:    route.Port,
		Transport:       route.Transport,
		PinnedIP:        net.IP(addresses[0].AsSlice()),
	})
	if err != nil {
		reason := "originate_submission_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		return sqlc.Call{}, apperror.NewServiceUnavailable("submit SIP origination", err)
	}

	return s.repo.Get(ctx, organizationID, call.ID)
}
