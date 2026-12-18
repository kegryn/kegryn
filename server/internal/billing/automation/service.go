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
)

type Service struct {
	db      *pgxpool.Pool
	client  recharger
	product string
	funds   *wallet.Service
}

func NewService(db *pgxpool.Pool, client recharger, catalog *plans.Catalog, funds *wallet.Service) *Service {
	return &Service{db: db, client: client, product: catalog.TopUp.ProductID, funds: funds}
}

func (s *Service) settings(ctx context.Context, org uuid.UUID) (sqlc.BillingCreditBalance, error) {
	b, err := sqlc.New(s.db).GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.BillingCreditBalance{ThresholdMicros: 5_000_000}, nil
	}
	return b, err
}

func (s *Service) updateLimits(ctx context.Context, org uuid.UUID, patch LimitsPatch) error {
	if !patch.valid() || patch == (LimitsPatch{}) {
		return ErrSettings
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := accounts.Ensure(ctx, tx, org); err != nil {
			return err
		}
		return saveLimits(ctx, sqlc.New(tx), org, patch)
	})
}

func saveLimits(ctx context.Context, q *sqlc.Queries, org uuid.UUID, patch LimitsPatch) error {
	return q.UpdateBillingLimits(ctx, sqlc.UpdateBillingLimitsParams{
		OrganizationID:     org,
		DailyLimitMicros:   patch.Daily,
		MonthlyLimitMicros: patch.Monthly,
		MaxCallSeconds:     patch.Duration,
	})
}

func (s *Service) configure(ctx context.Context, org uuid.UUID, r RechargeSettings, legacy LimitsPatch) error {
	if !legacy.valid() ||
		r.Threshold < 0 || r.Amount < 0 || r.Amount%10000 != 0 || r.RechargeLimit < 0 ||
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
		err = q.ConfigureBillingRecharge(ctx, sqlc.ConfigureBillingRechargeParams{
			OrganizationID:         org,
			ThresholdMicros:        r.Threshold,
			RechargeMicros:         r.Amount,
			RechargeSubscriptionID: subscription,
			RechargeLimitMicros:    r.RechargeLimit,
		})
		if err != nil || legacy == (LimitsPatch{}) {
			return err
		}
		return saveLimits(ctx, q, org, legacy)
	})
}
