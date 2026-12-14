package admission

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func reserve(ctx context.Context, tx pgx.Tx, r Request, m, p int64, end time.Time) error {
	_, err := tx.Exec(ctx, "DELETE FROM billing_reservations WHERE organization_id=$1 AND call_id=$2 AND expires_at<=clock_timestamp()", r.OrganizationID, r.CallID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO billing_reservations(organization_id,call_id,monthly_micros,prepaid_micros,expires_at) VALUES($1,$2,$3,$4,$5)`, r.OrganizationID, r.CallID, m, p, end)
	return err
}
