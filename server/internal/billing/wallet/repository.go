package wallet

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func Post(ctx context.Context, tx pgx.Tx, org uuid.UUID, bucket, kind, key string, amount int64) error {
	_, err := sqlc.New(tx).AppendBillingLedgerEntry(ctx, sqlc.AppendBillingLedgerEntryParams{OrganizationID: org, Bucket: bucket, Kind: kind, IdempotencyKey: key, AmountMicros: amount})
	return err
}

// Available serializes writers before reading active holds. Use READ COMMITTED.
func Available(ctx context.Context, tx pgx.Tx, org uuid.UUID) (Balance, error) {
	b, err := sqlc.New(tx).LockBillingCreditBalance(ctx, sqlc.LockBillingCreditBalanceParams{OrganizationID: org})
	if err != nil {
		return Balance{}, err
	}
	var v Balance
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(monthly_micros),0),coalesce(sum(prepaid_micros),0),count(*),statement_timestamp() FROM billing_reservations WHERE organization_id=$1 AND expires_at>statement_timestamp()`, org).Scan(&v.MonthlyMicros, &v.PrepaidMicros, &v.Calls, &v.Now)
	if err != nil {
		return Balance{}, err
	}
	v.PrepaidMicros = b.PrepaidMicros - v.PrepaidMicros
	v.MonthlyMicros = -v.MonthlyMicros
	if b.MonthlyExpiresAt.Valid && b.MonthlyExpiresAt.Time.After(v.Now) {
		v.MonthlyMicros += b.MonthlyMicros
		v.Expires = b.MonthlyExpiresAt.Time
	}
	return v, nil
}
