package subscriptions

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func Consume(ctx context.Context, tx pgx.Tx, c *plans.Catalog, kind string, d Data, notices *alerts.Service) error {
	if kind == "transaction.canceled" {
		return cancelCheckout(ctx, tx, d.ID)
	}
	if kind == "transaction.payment_failed" || kind == "transaction.past_due" {
		if d.Subscription == "" || d.Origin != "subscription_recurring" {
			return nil
		}
		if d.Paid == nil || d.Paid.Start.IsZero() {
			return ErrInvalid
		}
		org, err := owner(ctx, tx, d.Subscription, d.Customer)
		if err != nil {
			return err
		}
		q := sqlc.New(tx)
		n, err := q.MarkBillingRenewalFailed(ctx, sqlc.MarkBillingRenewalFailedParams{
			SubscriptionID: d.Subscription, PeriodStart: pgtype.Timestamptz{Time: d.Paid.Start, Valid: true},
		})
		if err != nil || n == 0 {
			return err
		}
		return notices.Billing(ctx, q, org, email.TemplatePaymentFailed, email.Data{}, "")
	}
	if kind == "transaction.completed" && d.Origin == "subscription_update" {
		return upgrade(ctx, tx, c, d, notices)
	}
	eligible := d.Origin == "api" || d.Origin == "web" || d.Origin == "subscription_recurring"
	if kind == "transaction.completed" && (d.Subscription == "" || !eligible) {
		return nil
	}
	if d.ID == "" || d.Customer == "" || len(d.Items) != 1 || d.Items[0].Quantity != 1 {
		return ErrInvalid
	}
	price := d.Items[0].Price
	p, err := c.Resolve(price.Product, price.ID)
	if err != nil {
		return err
	}
	if kind == "transaction.completed" {
		return grant(ctx, tx, d, p)
	}
	return syncSubscription(ctx, tx, kind == "subscription.created", d, p, c, notices)
}
