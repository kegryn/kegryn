package usage

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Service struct {
	wallet *wallet.Service
}

func NewService(funds *wallet.Service) *Service {
	return &Service{wallet: funds}
}

// ChargeToken commits with the invocation and only after signing succeeds.
func (s *Service) ChargeToken(ctx context.Context, tx pgx.Tx, inv sqlc.ToolInvocation) error {
	b, plan, err := s.wallet.Available(ctx, tx, inv.OrganizationID)
	if err != nil {
		return err
	}
	cost := plan.AuthorizationTokenMicros
	m, p, err := b.Split(cost)
	if err != nil {
		return err
	}
	r := Record{
		OrganizationID: inv.OrganizationID,
		Source:         inv.ID.String(),
		Meter:          "authorization_token",
		Quantity:       1,
		Occurred:       inv.AuthorizedAt.Time,
	}
	if err = Post(ctx, tx, r, cost, m, p); err != nil {
		return err
	}
	return wallet.Debit(ctx, tx, r.OrganizationID, m, p)
}

// Post records consumption from escrow or a locked wallet. A duplicate
// source must roll back the surrounding movement of funds.
func Post(ctx context.Context, tx pgx.Tx, r Record, unit, m, p int64) error {
	if r.Quantity <= 0 || r.Source == "" || r.Occurred.IsZero() || m < 0 || p < 0 || m+p != unit*r.Quantity {
		return wallet.ErrInvalidUsage
	}
	id, err := record(ctx, tx, r, unit, m+p)
	if err != nil {
		return err
	}
	for bucket, amount := range map[string]int64{"monthly": m, "prepaid": p} {
		if amount > 0 {
			if err = wallet.Post(
				ctx,
				tx,
				r.OrganizationID,
				bucket,
				"usage",
				"usage:"+id+":"+bucket,
				-amount,
			); err != nil {
				return err
			}
		}
	}
	return sqlc.New(tx).TrackBillingSpend(ctx, sqlc.TrackBillingSpendParams{
		OrganizationID: r.OrganizationID,
		Cost:           m + p,
	})
}
