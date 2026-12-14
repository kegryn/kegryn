package webhooks

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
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
	return q.CompleteBillingTopup(ctx, sqlc.CompleteBillingTopupParams{TransactionID: d.ID})
}
