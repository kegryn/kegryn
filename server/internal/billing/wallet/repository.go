package wallet

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func Post(ctx context.Context, tx pgx.Tx, org uuid.UUID, bucket, kind, key string, amount int64) error {
	_, err := sqlc.New(tx).AppendBillingLedgerEntry(ctx, sqlc.AppendBillingLedgerEntryParams{
		OrganizationID: org,
		Bucket:         bucket,
		Kind:           kind,
		IdempotencyKey: key,
		AmountMicros:   amount,
	})
	return err
}

// available serializes writers before reading active holds. Use READ COMMITTED.
func available(ctx context.Context, tx pgx.Tx, org uuid.UUID) (Balance, error) {
	b, err := lockBalance(ctx, tx, org)
	if err != nil {
		return Balance{}, err
	}
	held, err := sqlc.New(tx).SummarizeBillingReservations(ctx, sqlc.SummarizeBillingReservationsParams{
		OrganizationID: org,
	})
	if err != nil {
		return Balance{}, err
	}
	v := Balance{
		Now:           held.ObservedAt.Time,
		Calls:         int(held.Calls),
		PrepaidMicros: b.PrepaidMicros - held.Prepaid,
		MonthlyMicros: -held.Monthly,
	}
	if b.MonthlyExpiresAt.Valid && b.MonthlyExpiresAt.Time.After(v.Now) {
		v.MonthlyMicros += b.MonthlyMicros
		v.Expires = b.MonthlyExpiresAt.Time
	}
	return v, nil
}

func lockBalance(ctx context.Context, tx pgx.Tx, org uuid.UUID) (sqlc.BillingCreditBalance, error) {
	return sqlc.New(tx).LockBillingCreditBalance(ctx, sqlc.LockBillingCreditBalanceParams{OrganizationID: org})
}

func applyGrant(ctx context.Context, tx pgx.Tx, g MonthlyGrant) error {
	return sqlc.New(tx).GrantBillingCredits(ctx, sqlc.GrantBillingCreditsParams{
		OrganizationID: g.OrganizationID,
		Amount:         g.AmountMicros,
		PeriodEnd:      pgtype.Timestamptz{Time: g.End, Valid: true},
		SubscriptionID: g.SubscriptionID,
		PriceID:        g.PriceID,
	})
}
