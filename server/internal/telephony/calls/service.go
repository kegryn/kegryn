package calls

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/security/egress"
	"github.com/kegryn/kegryn/server/internal/telephony/routing"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"go.opentelemetry.io/otel/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

type Service struct {
	policy       *entitlements.Service
	repo         *Repository
	router       *routing.Service
	opensips     *opensipsintegration.Client
	egressPolicy egress.Policy
}

func NewService(
	repo *Repository,
	router *routing.Service,
	opensips *opensipsintegration.Client,
	policy *entitlements.Service,
) *Service {
	if repo == nil {
		panic("calls: repository is required")
	}
	if router == nil {
		panic("calls: routing service is required")
	}
	if opensips == nil {
		panic("calls: OpenSIPS client is required")
	}
	return &Service{
		policy:   policy,
		repo:     repo,
		router:   router,
		opensips: opensips,
	}
}

func (s *Service) SetEgressPolicy(policy egress.Policy) {
	s.egressPolicy = policy
}

func (s *Service) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	call, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return call, translateReadError(err)
	}
	window, err := s.policy.LogWindow(ctx, organizationID)
	if err != nil {
		return sqlc.Call{}, err
	}
	if window > 0 && isTerminalState(call.State) && call.CreatedAt.Time.Before(time.Now().Add(-window)) {
		return sqlc.Call{}, apperror.NewNotFound("call not found")
	}
	return call, nil
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID, req ListRequest) ([]sqlc.Call, error) {
	if err := validateOrganizationID(organizationID); err != nil {
		return nil, err
	}
	if err := validateListRequest(req); err != nil {
		return nil, err
	}
	window, err := s.policy.LogWindow(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, organizationID, req, window)
	if err != nil {
		return nil, apperror.NewInternal("list calls", err)
	}
	return items, nil
}

func (s *Service) Hangup(ctx context.Context, org, id uuid.UUID) (resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "hangup", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	// Ending a call must remain possible even when billing is unavailable.
	if err := validateIDs(org, id); err != nil {
		return err
	}
	call, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return translateReadError(err)
	}
	if isTerminalState(call.State) {
		return nil
	}
	if call.SipCallID == nil {
		return apperror.NewConflict("call has no SIP dialog identity")
	}
	if err := s.opensips.Hangup(ctx, *call.SipCallID); err != nil {
		return apperror.NewInternal("hangup OpenSIPS dialog", err)
	}
	return nil
}

func translateReadError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("call not found")
	}
	return apperror.NewInternal("get call", err)
}

func translateMutationError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewConflict("call state transition or route attribution is not allowed")
	}
	return apperror.NewInternal("update call", err)
}

func (s *Service) ObserveLifecycle(ctx context.Context, event LifecycleEvent) (resultErr error) {
	ctx, finish := observability.Begin(ctx, "telephony", "lifecycle", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	if event.CallID == uuid.Nil {
		return apperror.NewBadRequest("call lifecycle event requires call id")
	}
	snapshot, err := s.repo.GetLifecycleSnapshot(ctx, event.CallID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.NewInternal("resolve lifecycle call", err)
	}
	if snapshot.Direction == string(DirectionOutbound) {
		if sipCallID := strings.TrimSpace(event.SIPCallID); sipCallID != "" {
			if err := s.repo.BindOutboundSIPCallID(
				ctx,
				snapshot.OrganizationID,
				event.CallID,
				sipCallID,
			); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return apperror.NewConflict("outbound SIP Call-ID conflicts with existing call identity")
				}
				return apperror.NewInternal("persist outbound SIP Call-ID", err)
			}
		}
	}

	if lifecycleAlreadyApplied(snapshot, event.Type) {
		return nil
	}

	switch event.Type {
	case LifecycleInitiated:
		return nil
	case LifecycleRinging:
		_, err = s.MarkRinging(ctx, snapshot.OrganizationID, event.CallID)
	case LifecycleAnswered:
		_, err = s.MarkAnswered(ctx, snapshot.OrganizationID, event.CallID)
	case LifecycleActive:
		_, err = s.MarkActive(ctx, snapshot.OrganizationID, event.CallID)
	case LifecycleHeld:
		_, err = s.MarkHeld(ctx, snapshot.OrganizationID, event.CallID)
	case LifecycleResumed:
		_, err = s.MarkResumed(ctx, snapshot.OrganizationID, event.CallID)
	case LifecycleCompleted:
		_, err = s.MarkCompleted(ctx, snapshot.OrganizationID, event.CallID, event.HangupReason)
	case LifecycleFailed:
		_, err = s.MarkFailed(ctx, snapshot.OrganizationID, event.CallID, event.HangupReason)
	case LifecycleCancelled:
		_, err = s.MarkCancelled(ctx, snapshot.OrganizationID, event.CallID, event.HangupReason)
	default:
		return apperror.NewBadRequest("unsupported call lifecycle event")
	}

	return err
}

func lifecycleAlreadyApplied(snapshot LifecycleSnapshot, eventType LifecycleEventType) bool {
	switch eventType {
	case LifecycleInitiated:
		return true
	case LifecycleRinging:
		return snapshot.State != string(StateInitiating)
	case LifecycleAnswered:
		return snapshot.State == string(StateAnswered) || snapshot.State == string(StateActive) ||
			isTerminalState(snapshot.State)
	case LifecycleActive:
		return snapshot.State == string(StateActive) || isTerminalState(snapshot.State)
	case LifecycleHeld:
		return snapshot.MediaState == string(MediaStateHeld) || isTerminalState(snapshot.State)
	case LifecycleResumed:
		return snapshot.MediaState == string(MediaStateActive) || isTerminalState(snapshot.State)
	case LifecycleCompleted, LifecycleFailed, LifecycleCancelled:
		return isTerminalState(snapshot.State)
	default:
		return false
	}
}

func isTerminalState(state string) bool {
	return state == string(StateCompleted) || state == string(StateFailed) || state == string(StateCancelled)
}

func (s *Service) MarkRinging(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return s.transition(ctx, organizationID, id, s.repo.MarkRinging)
}

func (s *Service) MarkAnswered(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return s.transition(ctx, organizationID, id, s.repo.MarkAnswered)
}

func (s *Service) MarkActive(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return s.transition(ctx, organizationID, id, s.repo.MarkActive)
}

func (s *Service) MarkHeld(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return s.transition(ctx, organizationID, id, s.repo.MarkHeld)
}

func (s *Service) MarkResumed(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return s.transition(ctx, organizationID, id, s.repo.MarkResumed)
}

func (s *Service) MarkCompleted(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	reason = normalizeOptionalReason(reason)
	call, err := s.repo.MarkCompleted(ctx, organizationID, id, reason)
	return call, translateMutationError(err)
}

func (s *Service) MarkFailed(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	reason = normalizeOptionalReason(reason)
	call, err := s.repo.MarkFailed(ctx, organizationID, id, reason)
	return call, translateMutationError(err)
}

func (s *Service) MarkCancelled(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	reason = normalizeOptionalReason(reason)
	call, err := s.repo.MarkCancelled(ctx, organizationID, id, reason)
	return call, translateMutationError(err)
}

func (s *Service) transition(
	ctx context.Context,
	organizationID, id uuid.UUID,
	fn func(context.Context, uuid.UUID, uuid.UUID) (sqlc.Call, error),
) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	call, err := fn(ctx, organizationID, id)
	return call, translateMutationError(err)
}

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
	var route routing.OutboundRoute
	if len(req.FallbackTrunkIDs) > 0 {
		route, err = s.router.ResolveOutbound(ctx, routeRequest)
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
		route, err = s.router.ResolveOutbound(ctx, routeRequest)
	}
	if err != nil {
		reason := "route_resolution_failed"
		_, _ = s.repo.MarkFailed(ctx, organizationID, call.ID, &reason)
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
		OrganizationID: organizationID,
		ID:             call.ID,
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

func (s *Service) ExportTrace(ctx context.Context, org, id uuid.UUID) ([]byte, error) {
	if err := s.policy.CheckTraceExport(ctx, org); err != nil {
		return nil, err
	}
	call, err := s.Get(ctx, org, id)
	if err != nil {
		return nil, err
	}
	return callTrace(call)
}

// Build a stable lifecycle span from persisted timestamps. Never expose SIP
// addresses, media, credentials, or process-wide telemetry to a tenant.
func callTrace(call sqlc.Call) ([]byte, error) {
	if !call.StartedAt.Valid || !call.EndedAt.Valid || call.EndedAt.Time.Before(call.StartedAt.Time) {
		return nil, apperror.NewConflict("completed call timestamps required for trace export")
	}
	attr := func(k, v string) *common.KeyValue {
		return &common.KeyValue{
			Key:   k,
			Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: v}},
		}
	}
	digest := sha256.Sum256([]byte("kegryn.call/" + call.ID.String()))
	span := &tracepb.Span{
		TraceId:           digest[:16],
		SpanId:            digest[16:24],
		Name:              "kegryn.call",
		Kind:              tracepb.Span_SPAN_KIND_INTERNAL,
		StartTimeUnixNano: uint64(call.StartedAt.Time.UnixNano()),
		EndTimeUnixNano:   uint64(call.EndedAt.Time.UnixNano()),
		Attributes: []*common.KeyValue{
			attr("call.id", call.ID.String()),
			attr("call.direction", call.Direction),
			attr("call.state", call.State),
		},
	}
	if call.AnsweredAt.Valid && !call.AnsweredAt.Time.Before(call.StartedAt.Time) &&
		!call.AnsweredAt.Time.After(call.EndedAt.Time) {
		span.Events = []*tracepb.Span_Event{{
			Name:         "answered",
			TimeUnixNano: uint64(call.AnsweredAt.Time.UnixNano()),
		}}
	}
	batch := &tracepb.ResourceSpans{
		Resource: &resource.Resource{Attributes: []*common.KeyValue{attr("service.name", "kegryn")}},
		ScopeSpans: []*tracepb.ScopeSpans{{
			Scope: &common.InstrumentationScope{Name: "kegryn.telephony"},
			Spans: []*tracepb.Span{span},
		}},
	}
	return proto.Marshal(&collector.ExportTraceServiceRequest{ResourceSpans: []*tracepb.ResourceSpans{batch}})
}
