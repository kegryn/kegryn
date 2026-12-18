package entitlements

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct{ queries *sqlc.Queries }

func NewService(db sqlc.DBTX) *Service { return &Service{queries: sqlc.New(db)} }

func (s *Service) WithTx(tx pgx.Tx) *Service { return &Service{queries: s.queries.WithTx(tx)} }

func (s *Service) Resolve(ctx context.Context, org uuid.UUID, now time.Time) (plans.Plan, error) {
	state, err := load(ctx, s.queries, org, now)
	if err != nil {
		return plans.Plan{}, err
	}
	if !state.Enabled {
		return plans.Plan{}, ErrDenied
	}
	if state.Contract != nil {
		return *state.Contract, nil
	}
	if state.Code == plans.Enterprise {
		return plans.Plan{}, ErrDenied
	}
	if !state.paid(now) {
		return plans.Lookup(plans.Developer)
	}
	return plans.Lookup(state.Code)
}

// Lock and count in separate statements so a waiting transaction sees the
// preceding commit at READ COMMITTED. The caller holds the lock through its write.
func (s *Service) lockCapacity(ctx context.Context, tx pgx.Tx, org uuid.UUID) (*sqlc.Queries, plans.Plan, error) {
	bound := s.WithTx(tx)
	if _, err := bound.queries.LockBillingCapacity(ctx, sqlc.LockBillingCapacityParams{OrganizationID: org}); err != nil {
		return nil, plans.Plan{}, err
	}
	plan, err := bound.Resolve(ctx, org, time.Now())
	return bound.queries, plan, err
}

// CheckSession runs in the transaction that moves a pending session to starting.
func (s *Service) CheckSession(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	q, plan, err := s.lockCapacity(ctx, tx, org)
	if err != nil {
		return err
	}
	count, err := q.CountBillingCalls(ctx, sqlc.CountBillingCallsParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if count >= int64(plan.ConcurrentCalls) {
		return ErrCallLimit
	}
	return nil
}

// CheckSeat counts active members. An invitation does not reserve a seat.
func (s *Service) CheckSeat(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	q, plan, err := s.lockCapacity(ctx, tx, org)
	if err != nil {
		return err
	}
	count, err := q.CountBillingSeats(ctx, sqlc.CountBillingSeatsParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if count >= int64(plan.Seats) {
		return ErrSeatLimit
	}
	return nil
}

// CheckToolAccess validates the organization even for the standard tool.
func (s *Service) CheckToolAccess(ctx context.Context, org uuid.UUID, custom bool) error {
	allowed, err := s.CustomTokenPolicies(ctx, org)
	if err == nil && custom && !allowed {
		return apperror.NewForbidden("plan does not include custom token policies")
	}
	return err
}

func (s *Service) CustomTokenPolicies(ctx context.Context, org uuid.UUID) (bool, error) {
	plan, err := s.Resolve(ctx, org, time.Now())
	return plan.CustomAuthorizationPolicies, err
}

func (s *Service) CheckStorage(ctx context.Context, org uuid.UUID, kmsKeyID string) error {
	plan, err := s.Resolve(ctx, org, time.Now())
	if err != nil {
		return err
	}
	if kmsKeyID != "" && !plan.CustomerManagedKMS {
		return apperror.NewForbidden("plan does not include customer-managed KMS")
	}
	if !plan.BYOSAudio {
		return apperror.NewForbidden("plan does not include external audio storage")
	}
	return nil
}

func (s *Service) MaxLogWindow(ctx context.Context, org uuid.UUID) (time.Duration, error) {
	plan, err := s.Resolve(ctx, org, time.Now())
	return plan.LogRetention, err
}

// LogWindow honors shorter customer settings while always enforcing the plan ceiling.
func (s *Service) LogWindow(ctx context.Context, org uuid.UUID) (time.Duration, error) {
	maxWindow, err := s.MaxLogWindow(ctx, org)
	if err != nil {
		return maxWindow, err
	}
	row, err := s.queries.GetRetentionPolicy(ctx, sqlc.GetRetentionPolicyParams{
		OrganizationID: org, Resource: "conversations",
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Enabled) {
		return maxWindow, nil
	}
	if err != nil {
		return 0, err
	}
	return min(maxWindow, time.Duration(row.RetentionDays)*24*time.Hour), nil
}

func (s *Service) CheckFailover(ctx context.Context, org uuid.UUID) error {
	plan, err := s.Resolve(ctx, org, time.Now())
	if err != nil {
		return err
	}
	if !plan.MultiTrunkFailover {
		return apperror.NewForbidden("plan does not include multi-trunk failover")
	}
	return nil
}

func (s *Service) CheckAuditExport(ctx context.Context, org uuid.UUID) error {
	plan, err := s.Resolve(ctx, org, time.Now())
	if err != nil {
		return err
	}
	if !plan.AdvancedAuditGovernance {
		return apperror.NewForbidden("plan does not include audit export")
	}
	return nil
}

func (s *Service) CheckTraceExport(ctx context.Context, org uuid.UUID) error {
	plan, err := s.Resolve(ctx, org, time.Now())
	if err != nil {
		return err
	}
	if !plan.TraceExport {
		return apperror.NewForbidden("plan does not include trace export")
	}
	return nil
}

// GraceEnd shares the same eligibility checks as runtime admission.
func GraceEnd(ctx context.Context, q *sqlc.Queries, org uuid.UUID, now time.Time) (time.Time, error) {
	state, err := load(ctx, q, org, now)
	if err != nil || state.Contract != nil || !state.paid(now) || now.Before(*state.PaidUntil) {
		return time.Time{}, err
	}
	end := state.PaidUntil.Add(renewalGrace)
	if state.StopAt != nil && state.StopAt.Before(end) {
		end = *state.StopAt
	}
	return end, nil
}
