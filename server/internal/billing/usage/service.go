package usage

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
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
		var m, p int64
		err = tx.QueryRow(ctx, `DELETE FROM billing_reservations WHERE organization_id=$1 AND call_id=$2 AND expires_at>$3 RETURNING monthly_micros,prepaid_micros`, r.OrganizationID, r.CallID, b.Now).Scan(&m, &p)
		if err != nil {
			return err
		}
		b.MonthlyMicros = m
		b.PrepaidMicros = p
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
	_, err = tx.Exec(ctx, `UPDATE billing_credit_balances SET monthly_micros=monthly_micros-$2,prepaid_micros=prepaid_micros-$3 WHERE organization_id=$1`, r.OrganizationID, m, p)
	return err
}
