package automation

import (
	"context"
	"errors"
	"time"

	"github.com/PaddleHQ/paddle-go-sdk/v6/pkg/paddleerr"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s *Service) RunReconciliation(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := s.Run(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Claim before dispatch. A crash after this commit leaves a pending attempt,
// never permission for another worker to repeat an external payment.
func (s *Service) Run(ctx context.Context) error {
	if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		stale, err := q.StaleBillingRecharges(ctx)
		if err != nil {
			return err
		}
		for _, r := range stale {
			if err = Fail(ctx, q, r, "uncertain", nil, s.Alerts); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	var failures []error
	for range 100 {
		var attempt sqlc.BillingRecharge
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			b, err := q.NextBillingWallet(ctx)
			if err != nil {
				return err
			}
			attempt, err = s.inspect(ctx, tx, b)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if attempt.AmountMicros == 0 {
			continue
		}
		err = s.client.Recharge(
			ctx,
			attempt.SubscriptionID,
			attempt.ProductID,
			attempt.ID.String(),
			attempt.AmountMicros/10000,
		)
		if err != nil {
			status := "uncertain"
			var api *paddleerr.Error
			if errors.As(err, &api) && api.Status >= 400 && api.Status < 500 && api.Status != 408 {
				status = "failed"
			}
			saveErr := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
				q := sqlc.New(tx)
				current, e := q.LockBillingRecharge(ctx, sqlc.LockBillingRechargeParams{ID: attempt.ID})
				if e != nil || current.Status != "pending" {
					return e
				}
				return Fail(ctx, q, current, status, nil, s.Alerts)
			})
			failures = append(failures, errors.Join(err, saveErr))
		}
	}
	return errors.Join(failures...)
}

func (s *Service) inspect(ctx context.Context, tx pgx.Tx, b sqlc.BillingWallet) (sqlc.BillingRecharge, error) {
	var none sqlc.BillingRecharge
	q := sqlc.New(tx)
	org := b.OrganizationID
	audit := !b.AuditedAt.Valid || time.Since(b.AuditedAt.Time) >= time.Hour
	mismatch := b.LedgerMismatch
	if audit {
		delta, err := q.ReconcileBillingLedger(ctx, sqlc.ReconcileBillingLedgerParams{OrganizationID: org})
		if err != nil {
			return none, err
		}
		mismatch = delta.MonthlyDelta != 0 || delta.PrepaidDelta != 0
		if mismatch && !b.LedgerMismatch {
			if err = Notify(ctx, q, org, "ledger_mismatch", 0); err != nil {
				return none, err
			}
		}
	}
	funds, plan, err := s.funds.Available(ctx, tx, org)
	blocked := errors.Is(err, wallet.ErrFunds) || errors.Is(err, entitlements.ErrDenied)
	if err != nil && !blocked {
		return none, err
	}
	available := funds.MonthlyMicros + funds.PrepaidMicros
	low := !blocked && available <= b.ThresholdMicros
	if low && !b.LowBalance {
		if err = Notify(ctx, q, org, "low_balance", available); err != nil {
			return none, err
		}
	}
	if !blocked && s.Alerts != nil {
		if err := s.walletAlerts(ctx, q, b, funds, low); err != nil {
			return none, err
		}
	}
	if err = q.ObserveBillingWallet(ctx, sqlc.ObserveBillingWalletParams{
		OrganizationID: org, LowBalance: low, LedgerMismatch: mismatch, Audited: audit,
	}); err != nil {
		return none, err
	}
	if !low || b.RechargeSubscriptionID == nil || mismatch || plan.Code == plans.Developer ||
		funds.Budget != nil && *funds.Budget <= available {
		return none, nil
	}
	attempt, err := q.BeginBillingRecharge(
		ctx,
		sqlc.BeginBillingRechargeParams{OrganizationID: org, ProductID: s.product},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, nil
	}
	return attempt, err
}

func Fail(
	ctx context.Context,
	q *sqlc.Queries,
	r sqlc.BillingRecharge,
	status string,
	transaction *string,
	notices *alerts.Service,
) error {
	if r.Status == status || r.Status == "completed" {
		return nil
	}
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
	template := email.TemplateRechargeSuspended
	if status == "failed" {
		template = email.TemplateRechargeFailed
	}
	return notices.Billing(ctx, q, r.OrganizationID, template, email.Data{AmountMicros: &r.AmountMicros}, "")
}
