package usage

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func record(ctx context.Context, tx pgx.Tx, r Record, unit, cost int64) (string, error) {
	q := sqlc.New(tx)
	row, err := q.CreateBillingUsageRecord(ctx, sqlc.CreateBillingUsageRecordParams{
		OrganizationID:  r.OrganizationID,
		Meter:           r.Meter,
		SourceKey:       r.Source,
		Quantity:        r.Quantity,
		OccurredAt:      pgtype.Timestamptz{Time: r.Occurred, Valid: true},
		UnitPriceMicros: unit,
		AmountMicros:    cost,
	})
	return row.ID.String(), err
}
