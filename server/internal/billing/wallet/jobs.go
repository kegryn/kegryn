package wallet

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// expire runs under the balance lock, including before a new grant replaces a period.
func expire(ctx context.Context, tx pgx.Tx, b sqlc.BillingCreditBalance) error {
	if b.MonthlyMicros == 0 {
		return nil
	}
	key := "expiry:" + b.MonthlyExpiresAt.Time.UTC().Format(time.RFC3339Nano)
	return Post(ctx, tx, b.OrganizationID, "monthly", "expiry", key, -b.MonthlyMicros)
}
