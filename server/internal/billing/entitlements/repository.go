package entitlements

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func load(ctx context.Context, q *sqlc.Queries, org uuid.UUID, now time.Time) (State, error) {
	row, err := q.GetBillingEntitlements(ctx, sqlc.GetBillingEntitlementsParams{
		OrganizationID: org,
		AsOf:           pgconv.TimeToTimestamptz(now),
	})
	if err != nil {
		return State{}, err
	}
	s := State{
		ExtraLines: int(row.ExtraLines),
		Enabled:    row.Enabled,
		Code:       plans.Code(row.PlanCode),
		Status:     row.Status,
	}
	if row.ConcurrentCalls > 0 {
		plan := plans.Contract(int(row.ConcurrentCalls), int(row.Seats),
			time.Duration(row.RetentionDays)*24*time.Hour,
			row.RuntimeSecondMicros, row.AuthorizationTokenMicros)
		s.Contract = &plan
	}
	if row.PeriodStart.Valid {
		s.Start = &row.PeriodStart.Time
	}
	if row.PeriodEnd.Valid {
		s.End = &row.PeriodEnd.Time
	}
	if row.LastGrantEnd.Valid {
		s.PaidUntil = &row.LastGrantEnd.Time
	}
	if row.ScheduledAction != nil && (*row.ScheduledAction == "pause" || *row.ScheduledAction == "cancel") &&
		row.ScheduledAt.Valid {
		s.StopAt = &row.ScheduledAt.Time
	}
	if row.FailedPeriodStart.Valid {
		s.FailedStart = &row.FailedPeriodStart.Time
	}
	return s, nil
}
