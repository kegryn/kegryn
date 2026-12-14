package entitlements

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func load(ctx context.Context, db sqlc.DBTX, org uuid.UUID) (State, error) {
	row, err := sqlc.New(db).GetBillingEntitlements(ctx, sqlc.GetBillingEntitlementsParams{OrganizationID: org})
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
	return s, nil
}
