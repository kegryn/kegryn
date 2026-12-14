package admission

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func reserve(ctx context.Context, tx pgx.Tx, r Request, m, p int64, end time.Time) error {
	q := sqlc.New(tx)
	err := q.ReleaseExpiredBillingReservation(ctx, sqlc.ReleaseExpiredBillingReservationParams{
		OrganizationID: r.OrganizationID,
		CallID:         r.CallID,
	})
	if err != nil {
		return err
	}
	return q.CreateBillingReservation(ctx, sqlc.CreateBillingReservationParams{
		OrganizationID: r.OrganizationID, CallID: r.CallID, MonthlyMicros: m, PrepaidMicros: p,
		ExpiresAt: pgtype.Timestamptz{Time: end, Valid: true},
	})
}

func ReleaseExpired(ctx context.Context, db sqlc.DBTX) error {
	return sqlc.New(db).ReleaseExpiredBillingReservations(ctx)
}
