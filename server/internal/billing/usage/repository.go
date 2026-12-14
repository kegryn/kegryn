package usage

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func record(ctx context.Context, tx pgx.Tx, r Record, unit, cost int64) (string, error) {
	q := sqlc.New(tx)
	row, err := q.CreateBillingUsageRecord(ctx, sqlc.CreateBillingUsageRecordParams{
		OrganizationID: r.OrganizationID,
		Meter:          r.Meter,
		SourceKey:      r.Source,
		Quantity:       r.Quantity,
		OccurredAt: pgtype.Timestamptz{Time: r.Occurred,
			Valid: true},
		UnitPriceMicros: unit,
		AmountMicros:    cost,
	})
	if err == pgx.ErrNoRows {
		previous, err := q.GetBillingUsageRecord(ctx, sqlc.GetBillingUsageRecordParams{
			OrganizationID: r.OrganizationID,
			Meter:          r.Meter,
			SourceKey:      r.Source,
		})
		if err == nil && previous.AmountMicros != cost {
			return "", wallet.ErrInvalidUsage
		}
		return "", err
	}
	return row.ID.String(), err
}

func consumeReservation(ctx context.Context, tx pgx.Tx, r Record, b wallet.Balance) (sqlc.ConsumeBillingReservationRow, error) {
	return sqlc.New(tx).ConsumeBillingReservation(ctx, sqlc.ConsumeBillingReservationParams{
		OrganizationID: r.OrganizationID, CallID: r.CallID, ObservedAt: pgtype.Timestamptz{
			Time:  b.Now,
			Valid: true,
		},
	})
}

func debit(ctx context.Context, tx pgx.Tx, r Record, m, p int64) error {
	return sqlc.New(tx).DebitBillingCredits(ctx, sqlc.DebitBillingCreditsParams{
		OrganizationID: r.OrganizationID,
		Monthly:        m,
		Prepaid:        p,
	})
}
