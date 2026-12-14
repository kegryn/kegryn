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
	held, err := sqlc.New(tx).SummarizeBillingReservations(ctx, sqlc.SummarizeBillingReservationsParams{OrganizationID: org})
	if err != nil {
		return Balance{}, err
	}
	v := Balance{Now: held.ObservedAt.Time, Calls: int(held.Calls), PrepaidMicros: b.PrepaidMicros - held.Prepaid, MonthlyMicros: -held.Monthly}
	if b.MonthlyExpiresAt.Valid && b.MonthlyExpiresAt.Time.After(v.Now) {
		v.MonthlyMicros += b.MonthlyMicros
		v.Expires = b.MonthlyExpiresAt.Time
	}
	return v, nil
}
