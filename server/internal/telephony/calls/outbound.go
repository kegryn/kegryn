package calls

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/leamout/leamout/server/internal/database/sqlc"
	opensipsintegration "github.com/leamout/leamout/server/internal/integrations/opensips"
	"github.com/leamout/leamout/server/internal/telephony/routing"
	"github.com/leamout/leamout/server/pkg/apperror"
)

func (s *Service) Create(ctx context.Context, organizationID uuid.UUID, req CreateRequest) (sqlc.Call, error) {
	if err := validateOrganizationID(organizationID); err != nil {
		return sqlc.Call{}, err
	}
	req, err := normalizeCreateRequest(req)
	if err != nil {
		return sqlc.Call{}, err
	}

	sipCallID := uuid.NewString() + "@kegryn.invalid"
	req.SIPCallID = &sipCallID
	call, err := s.repo.Create(ctx, organizationID, req)
	if err != nil {
		return sqlc.Call{}, apperror.NewInternal("create call", err)
	}
	if err := s.acquireOrganizationAdmission(ctx, organizationID, call.ID.String()); err != nil {
		reason := "plan_concurrent_limit"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		return sqlc.Call{}, err
	}

	decision, err := s.router.ResolveOutbound(ctx, routing.OutboundRequest{
		OrganizationID: organizationID,
		TrunkID:        req.TrunkID,
		Destination:    req.ToURI,
	})
	if err != nil {
		reason := "route_resolution_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		return sqlc.Call{}, err
	}
	route, ok := decision.Primary()
	if !ok {
		reason := "route_resolution_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		return sqlc.Call{}, apperror.NewNotFound("no eligible outbound route")
	}

	trunkID := route.TrunkID
	endpointID := route.TrunkEndpointID
	if _, err := s.repo.SetRouteAttribution(ctx, organizationID, call.ID, RouteAttribution{
		TrunkID: &trunkID, TrunkEndpointID: &endpointID,
	}); err != nil {
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		return sqlc.Call{}, apperror.NewInternal("set outbound route attribution", err)
	}
	if err := s.admission.Acquire(ctx, route.TrunkID, call.ID.String(), route.Limits); err != nil {
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		return sqlc.Call{}, admissionError(err)
	}

	addresses, err := s.egressPolicy.ResolveHost(ctx, route.Host)
	if err != nil || len(addresses) == 0 {
		_ = s.admission.Release(ctx, route.TrunkID, call.ID.String())
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		if err == nil {
			err = fmt.Errorf("trunk endpoint resolved to no addresses")
		}
		return sqlc.Call{}, apperror.NewBadRequest(fmt.Sprintf("resolve SIP trunk endpoint: %v", err))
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
		PinnedIP:        addresses[0],
	})
	if err != nil {
		_ = s.admission.Release(ctx, route.TrunkID, call.ID.String())
		_ = s.admission.ReleaseOrganization(ctx, organizationID, call.ID.String())
		reason := "originate_submission_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
		return sqlc.Call{}, apperror.NewServiceUnavailable("submit SIP origination", err)
	}

	return s.repo.Get(ctx, organizationID, call.ID)
}
