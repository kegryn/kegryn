package admission

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
)

// Reserve holds one call slot and its funding until the returned deadline.
// Callers must settle before expiry or stop the session.
func Reserve(ctx context.Context, tx pgx.Tx, r Request) (time.Time, error) {
	if r.Seconds <= 0 || r.Seconds > 3600 {
		return time.Time{}, wallet.ErrInvalidUsage
	}
	b, err := wallet.Available(ctx, tx, r.OrganizationID)
	if err != nil {
		return time.Time{}, err
	}
	plan, err := entitlements.Resolve(ctx, tx, r.OrganizationID, b.Now)
	if err != nil {
		return time.Time{}, err
	}
	if plan.Code == plans.Developer {
		b.MonthlyMicros = 0
	}
	if b.Calls >= plan.ConcurrentCalls {
		return time.Time{}, ErrLimit
	}
	cost, err := (wallet.Usage{RuntimeSeconds: r.Seconds}).CostMicros()
	if err != nil {
		return time.Time{}, err
	}
	m, p, err := b.Split(cost)
	if err != nil {
		return time.Time{}, err
	}
	end := b.Now.Add(time.Duration(r.Seconds) * time.Second)
	if m > 0 && end.After(b.Expires) {
		end = b.Expires
	}
	return end, reserve(ctx, tx, r, m, p, end)
}
