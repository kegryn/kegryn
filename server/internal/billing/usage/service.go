package usage

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
)

type Service struct {
	db     *pgxpool.Pool
	wallet *wallet.Service
}

func NewService(db *pgxpool.Pool, funds *wallet.Service) *Service {
	return &Service{db: db, wallet: funds}
}

// Consume acknowledges a meter event only after both the record and ledger commit.
func (s *Service) Consume(ctx context.Context, r Record) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.Settle(ctx, tx, r) })
}

// Settle participates in a caller-owned transaction so authorization and billing can commit together.
func (s *Service) Settle(ctx context.Context, tx pgx.Tx, r Record) error {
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
	b, _, err := s.wallet.Available(ctx, tx, r.OrganizationID)
	if err != nil {
		return err
	}
	if r.Meter == "runtime_second" {
		held, err := consumeReservation(ctx, tx, r, b)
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
	return debit(ctx, tx, r, m, p)
}
