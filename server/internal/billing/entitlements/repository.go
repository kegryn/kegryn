package entitlements

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func load(ctx context.Context, q *sqlc.Queries, org uuid.UUID) (State, error) {
	row, err := q.GetBillingEntitlements(ctx, sqlc.GetBillingEntitlementsParams{OrganizationID: org})
	if err != nil {
		return State{}, err
	}
	s := State{Enabled: row.Enabled, Code: plans.Code(row.PlanCode), Status: row.Status}
	if row.PeriodStart.Valid {
		s.Start = &row.PeriodStart.Time
	}
	if row.PeriodEnd.Valid {
		s.End = &row.PeriodEnd.Time
	}
	if row.LastGrantEnd.Valid {
		s.PaidUntil = &row.LastGrantEnd.Time
	}
	if row.ScheduledAction != nil && (*row.ScheduledAction == "pause" || *row.ScheduledAction == "cancel") && row.ScheduledAt.Valid {
		s.StopAt = &row.ScheduledAt.Time
	}
	if row.FailedPeriodStart.Valid {
		s.FailedStart = &row.FailedPeriodStart.Time
	}
	return s, nil
}
