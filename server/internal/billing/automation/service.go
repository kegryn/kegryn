package automation

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Service struct {
	Emails *email.Service

	db      *pgxpool.Pool
	client  *paddle.Client
	product string
	funds   *wallet.Service
}

func NewService(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog, funds *wallet.Service) *Service {
	return &Service{db: db, client: client, product: catalog.TopUp.ProductID, funds: funds}
}

func (s *Service) settings(ctx context.Context, org uuid.UUID) (sqlc.BillingWallet, error) {
	b, err := sqlc.New(s.db).GetBillingWallet(ctx, sqlc.GetBillingWalletParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.BillingWallet{ThresholdMicros: 5_000_000}, nil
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
		return sqlc.New(tx).UpdateBillingLimits(ctx, sqlc.UpdateBillingLimitsParams{
			OrganizationID:     org,
			DailyLimitMicros:   patch.Daily,
			MonthlyLimitMicros: patch.Monthly,
			MaxCallSeconds:     patch.Duration,
		})
	})
}

func (s *Service) configure(ctx context.Context, org uuid.UUID, r RechargeSettings) error {
	if r.Threshold < 0 || r.Amount < 0 || r.Amount%10000 != 0 || r.RechargeLimit < 0 ||
		r.AutoRecharge &&
			(r.Amount < plans.MinimumTopUpMicros || r.Amount <= r.Threshold || r.Amount > r.RechargeLimit) {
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
			sub, err := q.GetCurrentBillingSubscription(
				ctx,
				sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org},
			)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if customer == nil || sub.Status != "active" || sub.ScheduledAction != nil ||
				sub.PlanCode == string(plans.Enterprise) {
				return ErrSubscription
			}
			subscription = &sub.PaddleSubscriptionID
		}
		return q.ConfigureBillingRecharge(ctx, sqlc.ConfigureBillingRechargeParams{
			OrganizationID:         org,
			ThresholdMicros:        r.Threshold,
			RechargeMicros:         r.Amount,
			RechargeSubscriptionID: subscription,
			RechargeLimitMicros:    r.RechargeLimit,
		})
	})
}

func Fail(
	ctx context.Context,
	tx pgx.Tx,
	r sqlc.BillingRecharge,
	status string,
	transaction *string,
	emails *email.Service,
) error {
	if r.Status == status || r.Status == "completed" {
		return nil
	}
	q := sqlc.New(tx)
	if err := q.SetBillingRechargeStatus(
		ctx,
		sqlc.SetBillingRechargeStatusParams{ID: r.ID, Status: status, TransactionID: transaction},
	); err != nil {
		return err
	}
	if err := q.DisableBillingRecharge(ctx, sqlc.DisableBillingRechargeParams{
		OrganizationID: r.OrganizationID,
		SubscriptionID: r.SubscriptionID,
	}); err != nil {
		return err
	}
	if err := Notify(ctx, q, r.OrganizationID, "recharge_"+status, r.AmountMicros); err != nil {
		return err
	}
	return queueRechargeFailureEmail(ctx, tx, r, status, emails)
}

func queueRechargeFailureEmail(
	ctx context.Context,
	tx pgx.Tx,
	r sqlc.BillingRecharge,
	status string,
	emails *email.Service,
) error {
	if emails == nil {
		return nil
	}
	subject, template := "Automatic recharge is suspended", email.TemplateRechargeSuspended
	if status == "failed" {
		subject, template = "Automatic recharge failed", email.TemplateRechargeFailed
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: r.OrganizationID,
		OwnerOnly:      true,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  subject,
			Template: template,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				AmountMicros: &r.AmountMicros,
				ConsoleURL:   emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
