package calls

import (
	"context"
	"errors"
	"fmt"
		
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/security/egress"
	"github.com/kegryn/kegryn/server/internal/telephony/routing"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo                *Repository
	router              *routing.Service
	opensips             *opensipsintegration.Client
	controller          *calling.Controller
	channels            *calling.ChannelStore
	admission           *calling.AdmissionLimiter
	metrics             routeAttemptMetrics
	planConcurrency     func(context.Context, uuid.UUID) (int64, bool, error)
	egressPolicy        egress.Policy
}

type routeAttemptMetrics interface {
	RouteAttempt(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		string,
		string,
		int,
	)
	EndpointSelection(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		bool,
	)
}

func NewService(repo *Repository, router *routing.Service, opensips *opensipsintegration.Client, metrics routeAttemptMetrics) *Service {
	if repo == nil { panic("calls: repository is required") }
	if router == nil { panic("calls: routing service is required") }
	if opensips == nil { panic("calls: OpenSIPS client is required") }
	return &Service{repo: repo, router: router, opensips: opensips, metrics: metrics}
}

func (s *Service) SetEgressPolicy(policy egress.Policy) {
	s.egressPolicy = policy
}func (s *Service) acquireOrganizationAdmission(
	ctx context.Context,
	organizationID uuid.UUID,
	leaseID string,
) error {
	if s.planConcurrency == nil {
		return apperror.NewServiceUnavailable(
			"commercial plan limit service is unavailable",
			nil,
		)
	}
	maxConcurrent, limited, err := s.planConcurrency(ctx, organizationID)
	if err != nil {
		return err
	}
	if !limited {
		return nil
	}
	if err := s.admission.AcquireOrganization(
		ctx,
		organizationID,
		leaseID,
		maxConcurrent,
	); err != nil {
		if errors.Is(err, calling.ErrPlanConcurrent) {
			return apperror.NewPaymentRequired("organization concurrent call limit exceeded")
		}
		return apperror.NewServiceUnavailable("organization admission service unavailable", err)
	}
	return nil
}func (s *Service) rejectInbound(_ context.Context, _ string, cause error) error {
	return cause
}
func (s *Service) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	call, err := s.repo.Get(ctx, organizationID, id)
	return call, translateReadError(err)
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID, req ListRequest) ([]sqlc.Call, error) {
	if err := validateOrganizationID(organizationID); err != nil {
		return nil, err
	}
	if err := validateListRequest(req); err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, organizationID, req)
	if err != nil {
		return nil, apperror.NewInternal("list calls", err)
	}
	return items, nil
}

func (s *Service) SetRouteAttribution(ctx context.Context, organizationID, id uuid.UUID, route RouteAttribution) (sqlc.Call, error) {
	if err := validateIDs(organizationID, id); err != nil {
		return sqlc.Call{}, err
	}
	if err := validateRouteAttribution(route); err != nil {
		return sqlc.Call{}, err
	}
	call, err := s.repo.SetRouteAttribution(ctx, organizationID, id, route)
	return call, translateMutationError(err)
}
func (s *Service) Hangup(ctx context.Context, org, id uuid.UUID) error {
	call, err := s.Get(ctx, org, id)
	if err != nil {
		return err
	}
	if isTerminalState(call.State) {
		return nil
	}
	if call.SipCallId == nil {
		return apperror.NewConflict("call has no SIP dialog identity")
	}
	if err := s.opensips.Hangup(ctx, *call.SipCallId); err != nil {
		return apperror.NewInternal("hangup OpenSIPS dialog", err)
	}
	return nil
}func (s *Service) Resume(ctx context.Context, org, id uuid.UUID) error {
	call, channelID, err := s.controlContext(ctx, org, id)
	if err != nil {
		return err
	}
	if call.State != string(StateAnswered) && call.State != string(StateActive) {
		return apperror.NewConflict("call cannot be resumed in its current state")
	}
	if call.MediaState == string(MediaStateActive) {
		return nil
	}
	if err := s.controller.Resume(ctx, channelID); err != nil {
		return apperror.NewInternal("resume call", err)
	}
	return nil
}func (s *Service) Record(ctx context.Context, org, id uuid.UUID, req RecordActionRequest) error {
	req, err := normalizeRecord(req)
	if err != nil {
		return err
	}
	return s.control(ctx, org, id, []State{StateAnswered, StateActive}, func(channelID string) error {
		return s.controller.Record(ctx, channelID, calling.RecordRequest{Path: req.Path, Action: req.Action})
	})
}func (s *Service) controlContext(ctx context.Context, org, id uuid.UUID) (sqlc.Call, string, error) {
	call, err := s.Get(ctx, org, id)
	if err != nil {
		return sqlc.Call{}, "", err
	}
	channelID, err := s.channels.Get(ctx, id)
	if errors.Is(err, calling.ErrChannelUnavailable) {
		return sqlc.Call{}, "", apperror.NewConflict("call has no active media channel")
	}
	if err != nil {
		return sqlc.Call{}, "", apperror.NewInternal("resolve call channel", err)
	}
	return call, channelID, nil
}

func admissionError(err error) error {
	switch {
	case errors.Is(err, calling.ErrAdmissionCPS):
		return apperror.NewTooManyRequests("trunk CPS limit exceeded")
	case errors.Is(err, calling.ErrAdmissionConcurrent):
		return apperror.NewTooManyRequests("trunk concurrent call limit exceeded")
	default:
		return apperror.NewServiceUnavailable("trunk admission service unavailable", err)
	}
}

func admissionFailureReason(err error) string {
	switch {
	case errors.Is(err, calling.ErrAdmissionCPS):
		return "trunk_cps_limit"
	case errors.Is(err, calling.ErrAdmissionConcurrent):
		return "trunk_concurrent_limit"
	default:
		return "trunk_admission_failed"
	}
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

func (s *Service) ObserveLifecycle(ctx context.Context, event LifecycleEvent) error {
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
			if err := s.repo.BindOutboundSIPCallID(ctx, snapshot.OrganizationID, event.CallID, sipCallID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return apperror.NewConflict("outbound SIP Call-ID conflicts with existing call identity")
				}
				return apperror.NewInternal("persist outbound SIP Call-ID", err)
			}
		}
	}

	if !isTerminalLifecycle(event.Type) {
		if err := s.admission.RefreshOrganization(
			ctx,
			snapshot.OrganizationID,
			event.CallID,
		); err != nil {
			return apperror.NewServiceUnavailable("refresh organization call lease", err)
		}
		if snapshot.TrunkID != nil {
			if err := s.admission.Refresh(ctx, *snapshot.TrunkID, event.CallID); err != nil {
				return apperror.NewServiceUnavailable("refresh trunk call lease", err)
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
		return snapshot.State == string(StateAnswered) || snapshot.State == string(StateActive) || isTerminalState(snapshot.State)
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

func isTerminalLifecycle(eventType LifecycleEventType) bool {
	return eventType == LifecycleCompleted || eventType == LifecycleFailed || eventType == LifecycleCancelled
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

// ResolveLifecycleCall returns the canonical call row for an internal
// lifecycle event without requiring the worker to already know tenant context.
// Unknown or stale event identities are ignored.
func (s *Service) ResolveLifecycleCall(ctx context.Context, id uuid.UUID) (sqlc.Call, error) {
	if id == uuid.Nil {
		return sqlc.Call{}, apperror.NewBadRequest("call lifecycle event requires call id")
	}
	snapshot, err := s.repo.GetLifecycleSnapshot(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Call{}, nil
	}
	if err != nil {
		return sqlc.Call{}, apperror.NewInternal("resolve lifecycle call", err)
	}
	call, err := s.repo.Get(ctx, snapshot.OrganizationID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Call{}, nil
	}
	if err != nil {
		return sqlc.Call{}, apperror.NewInternal("get lifecycle call", err)
	}
	return call, nil
}

// cleanupTerminalAdmissionAfterLifecycle releases admission capacity promptly
// after the terminal transition commits. A transient failure is safe: the
// transaction also persisted a cleanup marker for the worker to retry.
// Lifecycle consumers must still observe the terminal event even when Redis
// is temporarily unavailable.// cleanupTerminalAdmission is idempotent: Redis ZREM, channel deletion and the
// durable queue deletion can safely run again after a partial failure.