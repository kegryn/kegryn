package admission

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// The caller already owns the session row. Moving money into escrow
// changes spendability only. Ledger entries are posted on consumption.
func reserve(ctx context.Context, tx pgx.Tx, s sqlc.RuntimeSession, charged int64) error {
	funds := wallet.NewService(entitlements.NewService(tx))
	b, plan, err := funds.Available(ctx, tx, s.OrganizationID)
	if err != nil {
		return err
	}
	m, p, err := b.Split(leaseSeconds * plan.RuntimeSecondMicros)
	if err != nil {
		return err
	}
	if err = wallet.Debit(ctx, tx, s.OrganizationID, m, p); err != nil {
		return err
	}
	end := b.Now.Add(leaseSeconds * time.Second)
	if s.StartedAt.Valid {
		end = s.StartedAt.Time.Add(time.Duration(charged+leaseSeconds) * time.Second)
	}
	return sqlc.New(tx).CreateBillingReservation(ctx, sqlc.CreateBillingReservationParams{
		OrganizationID:  s.OrganizationID,
		CallID:          s.CallID,
		UnitPriceMicros: plan.RuntimeSecondMicros,
		ChargedSeconds:  charged,
		MonthlyMicros:   m,
		PrepaidMicros:   p,
		ExpiresAt:       pgtype.Timestamptz{Time: end, Valid: true},
		GrantEnd:        pgtype.Timestamptz{Time: b.Expires, Valid: m > 0},
	})
}
