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

func (s *Service) Configure(ctx context.Context, org uuid.UUID, r wallet.Settings) error {
	return s.configure(ctx, org, r, &r.UsageLimit, &r.DailyLimit, &r.MaxCallSeconds)
}

func (s *Service) configure(
	ctx context.Context,
	org uuid.UUID,
	r wallet.Settings,
	usageLimit, dailyLimit *int64,
	maxSeconds *int32,
) error {
	if (maxSeconds != nil && (*maxSeconds < 0 || *maxSeconds > 86400)) ||
		(dailyLimit != nil && *dailyLimit < 0) ||
		r.Threshold < 0 || r.Amount < 0 || r.Amount%10000 != 0 || r.RechargeLimit < 0 ||
		(usageLimit != nil && *usageLimit < 0) ||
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
			OrganizationID:         org,
			ThresholdMicros:        r.Threshold,
			RechargeMicros:         r.Amount,
			RechargeSubscriptionID: subscription,
			RechargeLimitMicros:    r.RechargeLimit,
			UsageLimitMicros:       usageLimit,
			DailyLimitMicros:       dailyLimit,
			MaxCallSeconds:         maxSeconds,
		})
	})
}
