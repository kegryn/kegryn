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
	state, err := load(ctx, s.queries, org)
	if err != nil {
		return plans.Plan{}, err
	}
	if !state.Enabled || state.Code == plans.Enterprise {
		return plans.Plan{}, ErrDenied
	}
	if !state.paid(now) {
		return plans.Lookup(plans.Developer)
	}
	return plans.Lookup(state.Code)
}

// Policy enforces local limits only. No payment, reservation or ledger writes.
type Policy struct {
	service *Service
	enabled bool
}

func NewPolicy(service *Service, enabled bool) *Policy {
	return &Policy{service: service, enabled: enabled}
}

func (p *Policy) Enabled() bool { return p.enabled }

func (p *Policy) locked(ctx context.Context, tx pgx.Tx, org uuid.UUID) (plans.Plan, error) {
	svc := p.service.WithTx(tx)
	if _, err := svc.queries.LockBillingCapacity(ctx, sqlc.LockBillingCapacityParams{OrganizationID: org}); err != nil {
		return plans.Plan{}, err
	}
	return svc.Resolve(ctx, org, time.Now())
}

// CheckSession runs in the transaction that moves a pending session to starting.
func (p *Policy) CheckSession(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	if !p.enabled {
		return nil
	}
	plan, err := p.locked(ctx, tx, org)
	if err != nil {
		return err
	}
	count, err := sqlc.New(tx).CountBillingCalls(ctx, sqlc.CountBillingCallsParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if count >= int64(plan.ConcurrentCalls) {
		return ErrCallLimit
	}
	return nil
}

// CheckSeat counts active members. An invitation does not reserve a seat.
func (p *Policy) CheckSeat(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	if !p.enabled {
		return nil
	}
	plan, err := p.locked(ctx, tx, org)
	if err != nil {
		return err
	}
	count, err := sqlc.New(tx).CountBillingSeats(ctx, sqlc.CountBillingSeatsParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if count >= int64(plan.Seats) {
		return ErrSeatLimit
	}
	return nil
}

// CheckToolAccess validates the organization even for the standard tool.
func (p *Policy) CheckToolAccess(ctx context.Context, org uuid.UUID) error {
	if !p.enabled {
		return nil
	}
	_, err := p.service.Resolve(ctx, org, time.Now())
	return err
}

func (p *Policy) CustomTokenPolicies(ctx context.Context, org uuid.UUID) (bool, error) {
	if !p.enabled {
		return true, nil
	}
	plan, err := p.service.Resolve(ctx, org, time.Now())
	return plan.CustomAuthorizationPolicies, err
}

func (p *Policy) CheckStorage(ctx context.Context, org uuid.UUID) error {
	if !p.enabled {
		return nil
	}
	plan, err := p.service.Resolve(ctx, org, time.Now())
	if err != nil {
		return err
	}
	if !plan.BYOSAudio {
		return apperror.NewForbidden("plan does not include external audio storage")
	}
	return nil
}

func (p *Policy) MaxLogWindow(ctx context.Context, org uuid.UUID) (time.Duration, error) {
	if !p.enabled {
		return 0, nil
	}
	plan, err := p.service.Resolve(ctx, org, time.Now())
	return plan.LogRetention, err
}

// LogWindow honors shorter customer settings while always enforcing the plan ceiling.
func (p *Policy) LogWindow(ctx context.Context, org uuid.UUID) (time.Duration, error) {
	maxWindow, err := p.MaxLogWindow(ctx, org)
	if err != nil || !p.enabled {
		return maxWindow, err
	}
	row, err := p.service.queries.GetRetentionPolicy(ctx, sqlc.GetRetentionPolicyParams{
		OrganizationID: org, Resource: "conversations",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return maxWindow, nil
	}
	if err != nil {
		return 0, err
	}
	if !row.Enabled {
		return maxWindow, nil
	}
	return min(maxWindow, time.Duration(row.RetentionDays)*24*time.Hour), nil
}
