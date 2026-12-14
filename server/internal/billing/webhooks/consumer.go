package webhooks

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// Only the server's checkout binding selects the organization and credit amount.
func creditTopUp(ctx context.Context, tx pgx.Tx, d subscriptions.Data) error {
	q := sqlc.New(tx)
	t, err := q.LockBillingTopup(ctx, sqlc.LockBillingTopupParams{TransactionID: d.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || t.CreditedAt.Valid {
		return err
	}
	totals := d.Details.Totals
	cents := t.AmountMicros / 10000
	total, err := strconv.ParseInt(totals.Total, 10, 64)
	if err != nil || total < cents || totals.Subtotal != strconv.FormatInt(cents, 10) || totals.Discount != "0" || totals.Credit != "0" ||
		d.Customer == "" || d.Status != "completed" || d.Currency != "USD" || d.Paid != nil || len(d.Items) != 1 {
		return subscriptions.ErrInvalid
	}
	item := d.Items[0]
	if item.Price.BillingCycle != nil || item.Price.ID != t.PriceID || item.Price.Product != t.ProductID || int64(item.Quantity) != t.AmountMicros/1_000_000 {
		return subscriptions.ErrInvalid
	}
	if err = accounts.Bind(ctx, tx, t.OrganizationID, d.Customer); err != nil {
		return err
	}
	if err = wallet.Post(ctx, tx, t.OrganizationID, "prepaid", "topup", "topup:"+d.ID, t.AmountMicros); err != nil {
		return err
	}
	if err = wallet.ReturnCredits(ctx, tx, t.OrganizationID, 0, t.AmountMicros); err != nil {
		return err
	}
	if err = q.RecordBillingFunding(ctx, sqlc.RecordBillingFundingParams{
		TransactionID: d.ID, OrganizationID: t.OrganizationID, CustomerID: d.Customer, TotalCents: total, GrantedMicros: t.AmountMicros,
	}); err != nil {
		return err
	}
	return q.CompleteBillingTopup(ctx, sqlc.CompleteBillingTopupParams{TransactionID: d.ID})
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
	b, err := q.LockBillingCreditBalance(ctx, sqlc.LockBillingCreditBalanceParams{OrganizationID: f.OrganizationID})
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
