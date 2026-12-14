package wallet

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// expire runs under the balance lock, including before a new grant replaces a period.
func expire(ctx context.Context, tx pgx.Tx, b sqlc.BillingCreditBalance) error {
	if b.MonthlyMicros == 0 {
		return nil
	}
	return Post(ctx, tx, b.OrganizationID, "monthly", "expiry", "expiry:"+b.MonthlyExpiresAt.Time.UTC().Format(time.RFC3339Nano), -b.MonthlyMicros)
}

func Grant(ctx context.Context, tx pgx.Tx, org uuid.UUID, key, subscription, price string, start, end time.Time, amount int64) error {
	b, err := sqlc.New(tx).LockBillingCreditBalance(ctx, sqlc.LockBillingCreditBalanceParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if b.LastGrantEnd.Valid && !end.After(b.LastGrantEnd.Time) {
		return nil
	}
	now := time.Now()
	if !end.After(now) {
		return nil
	}
	if start.After(now) || amount <= 0 {
		return ErrInvalidUsage
	}
	if err = expire(ctx, tx, b); err != nil {
		return err
	}
	if err = Post(ctx, tx, org, "monthly", "grant", "transaction:"+key, amount); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE billing_credit_balances SET monthly_micros=$2,monthly_expires_at=$3,last_grant_end=$3,paid_subscription_id=$4,paid_price_id=$5 WHERE organization_id=$1`, org, amount, end, subscription, price)
	return err
}
