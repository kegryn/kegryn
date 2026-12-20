package wallet

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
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

// Balances exclude escrow. Serialize all changes on the organization wallet.
func available(ctx context.Context, tx pgx.Tx, org uuid.UUID) (Balance, error) {
	b, err := lockBalance(ctx, tx, org)
	if err == pgx.ErrNoRows {
		return Balance{}, ErrFunds
	}
	if err != nil {
		return Balance{}, err
	}
	state, err := sqlc.New(tx).BillingSpendingState(ctx, sqlc.BillingSpendingStateParams{OrganizationID: org})
	if err != nil {
		return Balance{}, err
	}
	if state.Disputed {
		return Balance{}, ErrFunds
	}
	v := Balance{
		Now:           state.ObservedAt.Time,
		PrepaidMicros: b.PrepaidMicros,
	}
	if b.UsageLimitMicros > 0 || b.DailyLimitMicros > 0 {
		held, err := sqlc.New(tx).BillingHeldMicros(ctx, sqlc.BillingHeldMicrosParams{OrganizationID: org})
		if err != nil {
			return Balance{}, err
		}
		remaining := b.UsageLimitMicros - Spent(b, v.Now)
		if b.DailyLimitMicros > 0 {
			daily := b.DailyLimitMicros - dailySpent(b, v.Now)
			if b.UsageLimitMicros == 0 || daily < remaining {
				remaining = daily
			}
		}
		remaining = max(remaining, 0) - held
		v.Budget = &remaining
	}
	if b.MonthlyExpiresAt.Valid && b.MonthlyExpiresAt.Time.After(v.Now) {
		v.MonthlyMicros = b.MonthlyMicros
		v.Expires = b.MonthlyExpiresAt.Time
	}
	return v, nil
}

func dailySpent(b sqlc.BillingWallet, now time.Time) int64 {
	if b.UsageDay.Time.Equal(now.UTC().Truncate(24 * time.Hour)) {
		return b.DailySpentMicros
	}
	return 0
}

// Spent and TrackBillingSpend use the same UTC calendar month.
func Spent(b sqlc.BillingWallet, now time.Time) int64 {
	now = now.UTC()
	if now.Year() != b.UsageMonth.Time.Year() || now.Month() != b.UsageMonth.Time.Month() {
		return 0
	}
	return b.SpentMicros
}

func ReturnCredits(ctx context.Context, tx pgx.Tx, org uuid.UUID, m, p int64) error {
	n, err := sqlc.New(tx).AddBillingCredits(ctx, sqlc.AddBillingCreditsParams{
		OrganizationID: org,
		Monthly:        m,
		Prepaid:        p,
	})
	if err == nil && n != 1 {
		return pgx.ErrNoRows
	}
	return err
}

func Debit(ctx context.Context, tx pgx.Tx, org uuid.UUID, m, p int64) error {
	return sqlc.New(tx).DebitBillingCredits(ctx, sqlc.DebitBillingCreditsParams{
		OrganizationID: org,
		Monthly:        m,
		Prepaid:        p,
	})
}

func lockBalance(ctx context.Context, tx pgx.Tx, org uuid.UUID) (sqlc.BillingWallet, error) {
	return sqlc.New(tx).LockBillingWallet(ctx, sqlc.LockBillingWalletParams{OrganizationID: org})
}

func applyGrant(ctx context.Context, tx pgx.Tx, g MonthlyGrant) error {
	return sqlc.New(tx).GrantBillingCredits(ctx, sqlc.GrantBillingCreditsParams{
		OrganizationID: g.OrganizationID,
		Amount:         g.AmountMicros,
		PeriodEnd:      pgconv.TimeToTimestamptz(g.End),
		SubscriptionID: g.SubscriptionID,
		PriceID:        g.PriceID,
	})
}

// RecordFunding bounds future reversals to the credit issued by this payment.
func RecordFunding(ctx context.Context, tx pgx.Tx, g MonthlyGrant) error {
	return sqlc.New(tx).RecordBillingFunding(ctx, sqlc.RecordBillingFundingParams{
		LineQuantity:   g.LineQuantity,
		TransactionID:  g.TransactionID,
		CustomerID:     g.CustomerID,
		OrganizationID: g.OrganizationID,
		SubscriptionID: &g.SubscriptionID,
		PeriodEnd:      pgconv.TimeToTimestamptz(g.End),
		TotalCents:     g.TotalCents,
		GrantedMicros:  g.AmountMicros,
		IsUpgrade:      g.IsUpgrade,
	})
}

func FundLines(
	ctx context.Context,
	tx pgx.Tx,
	org uuid.UUID,
	subscription string,
	end time.Time,
	quantity int32,
) error {
	n, err := sqlc.New(tx).FundConcurrencyLines(ctx, sqlc.FundConcurrencyLinesParams{
		OrganizationID: org,
		SubscriptionID: subscription,
		PeriodEnd:      pgconv.TimeToTimestamptz(end),
		Quantity:       quantity,
	})
	if err == nil && n != 1 {
		return pgx.ErrNoRows
	}
	return err
}
