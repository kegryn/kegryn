package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Service struct{ mail *email.Service }

func New(mail *email.Service) *Service { return &Service{mail: mail} }

// EvaluateWallet runs under the wallet lock. The funding ID distinguishes a newly
// exhausted wallet from one that has never received credits.
func (s *Service) EvaluateWallet(
	ctx context.Context,
	q *sqlc.Queries,
	b sqlc.BillingWallet,
	funds wallet.Balance,
	low bool,
) error {
	org := b.OrganizationID
	now := funds.Now.UTC()
	available := funds.MonthlyMicros + funds.PrepaidMicros
	if low && available == 0 {
		id, err := q.LatestAlertFunding(ctx, sqlc.LatestAlertFundingParams{OrganizationID: org})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			if err := s.queue(
				ctx,
				q,
				org,
				email.TemplateBalanceExhausted,
				email.Data{},
				id.String(),
			); err != nil {
				return err
			}
		}
	} else if low && !b.LowBalance {
		if err := s.queue(
			ctx,
			q,
			org,
			email.TemplateLowBalance,
			email.Data{AmountMicros: &available},
			"",
		); err != nil {
			return err
		}
	}
	for _, period := range []struct {
		name, key    string
		limit, spent int64
	}{
		{"Daily", now.Format("2006-01-02"), b.DailyLimitMicros, wallet.DailySpent(b, now)},
		{"Monthly", now.Format("2006-01"), b.UsageLimitMicros, wallet.Spent(b, now)},
	} {
		// Warn once at 80%, counting unsettled reservations like admission does.
		if period.limit <= 0 || period.spent < period.limit-period.limit/5-funds.HeldMicros {
			continue
		}
		template := email.TemplateSpendingWarning
		amount := period.limit
		if period.spent >= period.limit-funds.HeldMicros {
			template = email.TemplateSpendingLimit
		} else {
			amount = period.spent + funds.HeldMicros
		}
		data := email.Data{AmountMicros: &amount, LimitMicros: &period.limit, Period: period.name}
		if err := s.queue(ctx, q, org, template, data, period.key); err != nil {
			return err
		}
	}
	if b.PaidSubscriptionID != nil && b.LastGrantEnd.Valid && !now.Before(b.LastGrantEnd.Time) {
		end, err := entitlements.GraceEnd(ctx, q, org, now)
		if err != nil {
			return err
		}
		if end.After(now.Add(time.Minute)) && !end.After(now.Add(6*time.Hour)) {
			return s.queue(
				ctx,
				q,
				org,
				email.TemplateGracePeriodEnding,
				email.Data{GraceEndsAt: &end},
				end.UTC().Format(time.RFC3339),
			)
		}
	}
	return nil
}
