package entitlements

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func Resolve(ctx context.Context, db sqlc.DBTX, org uuid.UUID, now time.Time) (plans.Plan, error) {
	s, err := load(ctx, db, org)
	if err != nil {
		return plans.Plan{}, err
	}
	if !s.Enabled || s.Code == plans.Enterprise {
		return plans.Plan{}, ErrDenied
	}
	if !s.paid(now) {
		return plans.Lookup(plans.Developer)
	}
	return plans.Lookup(s.Code)
}
