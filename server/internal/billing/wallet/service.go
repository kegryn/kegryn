package wallet

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Service struct{ entitlements *entitlements.Service }

func NewService(local *entitlements.Service) *Service { return &Service{entitlements: local} }

// Available reads the effective plan and spendable credits under the same wallet lock.
func (s *Service) Available(ctx context.Context, tx pgx.Tx, org uuid.UUID) (Balance, plans.Plan, error) {
	b, err := available(ctx, tx, org)
	if err != nil {
		return Balance{}, plans.Plan{}, err
	}
	plan, err := s.entitlements.WithTx(tx).Resolve(ctx, org, b.Now)
	if err != nil {
		return Balance{}, plans.Plan{}, err
	}
	if plan.Code == plans.Developer {
		b.MonthlyMicros = 0
	}
	return b, plan, nil
}

// CostMicros quotes public rates. Contract-specific rates require separate pricing.
func (u Usage) CostMicros() (int64, error) {
	if u.RuntimeSeconds < 0 || u.AuthorizationTokens < 0 || u.RuntimeSeconds > math.MaxInt64/plans.RuntimeSecondMicros {
		return 0, ErrInvalidUsage
	}
	runtime := u.RuntimeSeconds * plans.RuntimeSecondMicros
	if u.AuthorizationTokens > (math.MaxInt64-runtime)/plans.AuthorizationTokenMicros {
		return 0, ErrInvalidUsage
	}
	return runtime + u.AuthorizationTokens*plans.AuthorizationTokenMicros, nil
}

func (b Balance) Split(amount int64) (int64, int64, error) {
	if b.Budget != nil && amount > *b.Budget {
		return 0, 0, ErrFunds
	}
	if amount <= 0 || b.MonthlyMicros < 0 || b.PrepaidMicros < 0 {
		return 0, 0, ErrFunds
	}
	monthly := min(amount, b.MonthlyMicros)
	if amount-monthly > b.PrepaidMicros {
		return 0, 0, ErrFunds
	}
	return monthly, amount - monthly, nil
}

// Grant replaces an older monthly allocation once per paid period.
func Grant(ctx context.Context, tx pgx.Tx, g MonthlyGrant) error {
	b, err := lockBalance(ctx, tx, g.OrganizationID)
	if err != nil {
		return err
	}
	if b.LastGrantEnd.Valid && !g.End.After(b.LastGrantEnd.Time) {
		return nil
	}
	now := time.Now()
	if !g.End.After(now) {
		return nil
	}
	if g.Start.After(now) || g.AmountMicros <= 0 {
		return ErrInvalidUsage
	}
	if err = expire(ctx, tx, b); err != nil {
		return err
	}
	if err = Post(ctx, tx, g.OrganizationID, "monthly", "grant", "transaction:"+g.TransactionID, g.AmountMicros); err != nil {
		return err
	}
	if err = RecordFunding(ctx, tx, g); err != nil {
		return err
	}
	return applyGrant(ctx, tx, g)
}

// expire runs under the balance lock, including before a new grant replaces a period.
func expire(ctx context.Context, tx pgx.Tx, b sqlc.BillingCreditBalance) error {
	if b.MonthlyMicros == 0 {
		return nil
	}
	key := "expiry:" + b.MonthlyExpiresAt.Time.UTC().Format(time.RFC3339Nano)
	return Post(ctx, tx, b.OrganizationID, "monthly", "expiry", key, -b.MonthlyMicros)
}

// Reader loads the wallet snapshot under the same lock as live charges.
type Reader struct {
	db    *pgxpool.Pool
	funds *Service
}

func NewReader(db *pgxpool.Pool, funds *Service) *Reader { return &Reader{db: db, funds: funds} }

func (s *Reader) Read(ctx context.Context, org uuid.UUID) (Snapshot, error) {
	var result Snapshot
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		b, err := q.LockBillingCreditBalance(ctx, sqlc.LockBillingCreditBalanceParams{OrganizationID: org})
		if errors.Is(err, pgx.ErrNoRows) {
			result.Threshold = 5_000_000
			return nil
		}
		if err != nil {
			return err
		}
		state, err := q.BillingSpendingState(ctx, sqlc.BillingSpendingStateParams{OrganizationID: org})
		if err != nil {
			return err
		}
		result = Snapshot{
			Settings: Settings{
				AutoRecharge:   b.RechargeSubscriptionID != nil,
				Threshold:      b.ThresholdMicros,
				Amount:         b.RechargeMicros,
				RechargeLimit:  b.RechargeLimitMicros,
				UsageLimit:     b.UsageLimitMicros,
				MaxCallSeconds: b.MaxCallSeconds,
				DailyLimit:     b.DailyLimitMicros,
			},
			Prepaid:     b.PrepaidMicros,
			DailySpent:  dailySpent(b, state.ObservedAt.Time),
			Spent:       Spent(b, state.ObservedAt.Time),
			Low:         b.LowBalance,
			Mismatch:    b.LedgerMismatch,
			Blocked:     state.Disputed,
			PrepaidDebt: b.PrepaidDebt,
			MonthlyDebt: b.MonthlyDebt,
		}
		if !state.Disputed {
			funds, _, err := s.funds.Available(ctx, tx, org)
			if err != nil {
				return err
			}
			result.Monthly = funds.MonthlyMicros
		}
		result.Held, err = q.BillingHeldMicros(ctx, sqlc.BillingHeldMicrosParams{OrganizationID: org})
		if err != nil {
			return err
		}
		latest, err := q.LatestBillingRecharge(ctx, sqlc.LatestBillingRechargeParams{OrganizationID: org})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		result.RechargeStatus = latest.Status
		return err
	})
	return result, err
}
