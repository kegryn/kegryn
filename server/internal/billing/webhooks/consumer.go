package webhooks

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

// Only the server's checkout binding selects the organization and credit amount.
func (s *Service) creditTopUp(ctx context.Context, tx pgx.Tx, d subscriptions.Data) error {
	q := sqlc.New(tx)
	t, err := q.LockBillingTopup(ctx, sqlc.LockBillingTopupParams{TransactionID: d.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || t.CreditedAt.Valid {
		return err
	}
	if len(d.Items) != 1 || d.Paid != nil {
		return subscriptions.ErrInvalid
	}
	item := d.Items[0]
	if item.Price.ID != t.PriceID || item.Price.Product != t.ProductID || int64(item.Quantity) != t.AmountMicros/1_000_000 {
		return subscriptions.ErrInvalid
	}
	if err = credit(ctx, tx, t.OrganizationID, t.AmountMicros, d); err != nil {
		return err
	}
	if err := q.CompleteBillingTopup(ctx, sqlc.CompleteBillingTopupParams{TransactionID: d.ID}); err != nil {
		return err
	}
	return s.Alerts.Billing(ctx, q, t.OrganizationID, email.TemplateCreditsAdded, email.Data{AmountMicros: &t.AmountMicros, Source: "Top-up"}, "")
}

func (s *Service) recharge(ctx context.Context, tx pgx.Tx, e Event) error {
	d := e.Data
	if len(d.Items) != 1 || d.Items[0].Price.CustomData.RechargeID == "" {
		return nil
	}
	item := d.Items[0]
	id, err := uuid.Parse(item.Price.CustomData.RechargeID)
	if err != nil {
		return subscriptions.ErrInvalid
	}
	q := sqlc.New(tx)
	r, err := q.LockBillingRecharge(ctx, sqlc.LockBillingRechargeParams{ID: id})
	if err != nil {
		return err
	}
	if d.ID == "" || r.CustomerID != d.Customer || r.SubscriptionID != d.Subscription || r.ProductID != item.Price.Product ||
		item.Quantity != 1 || item.Price.ID == "" || r.TransactionID != nil && *r.TransactionID != d.ID {
		return subscriptions.ErrInvalid
	}
	if r.Status == "completed" {
		return nil
	}
	if e.Type != "transaction.completed" {
		return automation.Fail(ctx, q, r, "failed", &d.ID, s.Alerts)
	}
	if err = credit(ctx, tx, r.OrganizationID, r.AmountMicros, d); err != nil {
		return err
	}
	if err := q.SetBillingRechargeStatus(ctx, sqlc.SetBillingRechargeStatusParams{ID: id, TransactionID: &d.ID, Status: "completed"}); err != nil {
		return err
	}
	return s.Alerts.Billing(ctx, q, r.OrganizationID, email.TemplateCreditsAdded, email.Data{AmountMicros: &r.AmountMicros, Source: "Automatic recharge"}, "")
}

func credit(ctx context.Context, tx pgx.Tx, org uuid.UUID, amount int64, d subscriptions.Data) error {
	totals := d.Details.Totals
	cents := amount / 10000
	total, err := strconv.ParseInt(totals.Total, 10, 64)
	if err != nil || total < cents || totals.Subtotal != strconv.FormatInt(cents, 10) || totals.Discount != "0" || totals.Credit != "0" ||
		d.Customer == "" || d.Status != "completed" || d.Currency != "USD" || d.Items[0].Price.BillingCycle != nil {
		return subscriptions.ErrInvalid
	}
	if err := accounts.Bind(ctx, tx, org, d.Customer); err != nil {
		return err
	}
	if err := wallet.Post(ctx, tx, org, "prepaid", "topup", "topup:"+d.ID, amount); err != nil {
		return err
	}
	if err := wallet.ReturnCredits(ctx, tx, org, 0, amount); err != nil {
		return err
	}
	if err := sqlc.New(tx).RecordBillingFunding(ctx, sqlc.RecordBillingFundingParams{
		TransactionID: d.ID, OrganizationID: org, CustomerID: d.Customer, TotalCents: total, GrantedMicros: amount,
	}); err != nil {
		return err
	}
	return nil
}

// Apply only the difference from the last reconciled total. Reversals
// arriving before the corresponding debit cannot create unearned credits.
func adjust(ctx context.Context, tx pgx.Tx, e Event) error {
	d := e.Data
	switch d.Action {
	case "refund", "chargeback", "chargeback_reverse", "chargeback_warning", "chargeback_warning_reverse":
	default:
		return nil
	}
	if d.ID == "" || d.Transaction == "" || d.Updated.IsZero() || d.Currency != "USD" {
		return subscriptions.ErrInvalid
	}
	amount, err := strconv.ParseInt(d.Totals.Total, 10, 64)
	if err != nil || amount < 0 {
		return subscriptions.ErrInvalid
	}
	q := sqlc.New(tx)
	f, err := q.LockBillingFunding(ctx, sqlc.LockBillingFundingParams{TransactionID: d.Transaction})
	if err != nil {
		return err
	}
	if f.CustomerID != d.Customer {
		return subscriptions.ErrUnbound
	}
	n, err := q.SaveBillingAdjustment(ctx, sqlc.SaveBillingAdjustmentParams{
		AdjustmentID: d.ID, TransactionID: d.Transaction, Action: d.Action, Status: d.Status, AmountCents: amount,
		ProviderUpdatedAt: pgtype.Timestamptz{Time: d.Updated, Valid: true},
	})
	if err != nil || n == 0 {
		return err
	}
	b, err := q.LockBillingWallet(ctx, sqlc.LockBillingWalletParams{OrganizationID: f.OrganizationID})
	if err != nil {
		return err
	}
	reversed, err := q.ReconcileBillingFunding(ctx, sqlc.ReconcileBillingFundingParams{TransactionID: d.Transaction})
	if err != nil || reversed == f.ReversedMicros {
		return err
	}
	delta := f.ReversedMicros - reversed
	bucket, kind := "prepaid", "refund"
	if delta > 0 {
		kind = "adjustment"
	}
	var monthly, prepaid int64
	if f.SubscriptionID == nil {
		prepaid = delta
	} else {
		// Historical adjustments must never debit or refill a later grant.
		if b.PaidSubscriptionID == nil || *b.PaidSubscriptionID != *f.SubscriptionID || !b.LastGrantEnd.Time.Equal(f.PeriodEnd.Time) {
			return nil
		}
		bucket, monthly = "monthly", delta
	}
	if err = wallet.Post(ctx, tx, f.OrganizationID, bucket, kind, "adjustment:"+e.ID, delta); err != nil {
		return err
	}
	return wallet.ReturnCredits(ctx, tx, f.OrganizationID, monthly, prepaid)
}
