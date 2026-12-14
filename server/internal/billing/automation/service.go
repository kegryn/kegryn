package automation

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Service struct {
	db      *pgxpool.Pool
	client  *paddle.Client
	product string
	funds   *wallet.Service
}

func NewService(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog, funds *wallet.Service) *Service {
	return &Service{db: db, client: client, product: catalog.TopUp.ProductID, funds: funds}
}

func (s *Service) Configure(ctx context.Context, org uuid.UUID, r Settings) error {
	return s.configure(ctx, org, r, &r.UsageLimit)
}

func (s *Service) configure(ctx context.Context, org uuid.UUID, r Settings, usageLimit *int64) error {
	if r.Threshold < 0 || r.Amount < 0 || r.Amount%10000 != 0 || r.RechargeLimit < 0 || (usageLimit != nil && *usageLimit < 0) ||
		r.AutoRecharge && (r.Amount < plans.MinimumTopUpMicros || r.Amount <= r.Threshold || r.Amount > r.RechargeLimit) {
		return ErrSettings
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		customer, err := accounts.Ensure(ctx, tx, org)
		if err != nil {
			return err
		}
		q := sqlc.New(tx)
		var subscription *string
		if r.AutoRecharge {
			sub, err := q.GetCurrentBillingSubscription(ctx, sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if customer == nil || sub.Status != "active" || sub.ScheduledAction != nil || sub.PlanCode == string(plans.Enterprise) {
				return ErrSubscription
			}
			subscription = &sub.PaddleSubscriptionID
		}
		return q.ConfigureBillingWallet(ctx, sqlc.ConfigureBillingWalletParams{
			OrganizationID: org, ThresholdMicros: r.Threshold, RechargeMicros: r.Amount,
			RechargeSubscriptionID: subscription, RechargeLimitMicros: r.RechargeLimit, UsageLimitMicros: usageLimit,
		})
	})
}

func (s *Service) Read(ctx context.Context, org uuid.UUID) (Snapshot, error) {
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
				AutoRecharge:  b.RechargeSubscriptionID != nil,
				Threshold:     b.ThresholdMicros,
				Amount:        b.RechargeMicros,
				RechargeLimit: b.RechargeLimitMicros,
				UsageLimit:    b.UsageLimitMicros,
			},
			Prepaid:     b.PrepaidMicros,
			Spent:       wallet.Spent(b, state.ObservedAt.Time),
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
