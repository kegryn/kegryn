package usage

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func settle(ctx context.Context, tx pgx.Tx, r Record) error {
	if r.Quantity <= 0 || r.Source == "" || r.Occurred.IsZero() {
		return wallet.ErrInvalidUsage
	}
	var u wallet.Usage
	var unit int64
	switch r.Meter {
	case "runtime_second":
		if r.CallID == uuid.Nil {
			return wallet.ErrInvalidUsage
		}
		r.Source = r.CallID.String() + ":" + r.Source
		unit = plans.RuntimeSecondMicros
		u.RuntimeSeconds = r.Quantity
	case "authorization_token":
		unit = plans.AuthorizationTokenMicros
		u.AuthorizationTokens = r.Quantity
	default:
		return wallet.ErrInvalidUsage
	}
	cost, err := u.CostMicros()
	if err != nil {
		return err
	}
	id, err := record(ctx, tx, r, unit, cost)
	if err != nil || id == "" {
		return err
	}
	b, err := wallet.Available(ctx, tx, r.OrganizationID)
	if err != nil {
		return err
	}
	plan, err := entitlements.Resolve(ctx, tx, r.OrganizationID, b.Now)
	if err != nil {
		return err
	}
	if plan.Code == plans.Developer {
		b.MonthlyMicros = 0
	}
	if r.Meter == "runtime_second" {
		held, err := sqlc.New(tx).ConsumeBillingReservation(ctx, sqlc.ConsumeBillingReservationParams{
			OrganizationID: r.OrganizationID, CallID: r.CallID, ObservedAt: pgtype.Timestamptz{Time: b.Now, Valid: true},
		})
		if err != nil {
			return err
		}
		b.MonthlyMicros = held.MonthlyMicros
		b.PrepaidMicros = held.PrepaidMicros
	}
	m, p, err := b.Split(cost)
	if err != nil {
		return err
	}
	for bucket, amount := range map[string]int64{"monthly": m, "prepaid": p} {
		if amount > 0 {
			if err = wallet.Post(ctx, tx, r.OrganizationID, bucket, "usage", "usage:"+id+":"+bucket, -amount); err != nil {
				return err
			}
		}
	}
	return sqlc.New(tx).DebitBillingCredits(ctx, sqlc.DebitBillingCreditsParams{OrganizationID: r.OrganizationID, Monthly: m, Prepaid: p})
}
