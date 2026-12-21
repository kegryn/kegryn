package subscriptions

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func Consume(
	ctx context.Context,
	tx pgx.Tx,
	c *plans.Catalog,
	kind string,
	d Data,
	emails *email.Service,
) error {
	if kind == "transaction.canceled" {
		return cancelCheckout(ctx, tx, d.ID)
	}
	if kind == "transaction.payment_failed" || kind == "transaction.past_due" {
		if d.Subscription != "" && d.Origin == "subscription_update" && hasLine(c, d.Items) {
			// prevent_change keeps the previously funded quantity in place.
			if kind != "transaction.payment_failed" {
				return nil
			}
			org, err := owner(ctx, tx, d.Subscription, d.Customer)
			if err != nil {
				return err
			}
			return queuePaymentFailureEmail(ctx, tx, org, emails)
		}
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
			SubscriptionID: d.Subscription,
			PeriodStart:    pgconv.TimeToTimestamptz(d.Paid.Start),
		})
		if err != nil || n == 0 {
			return err
		}
		return queuePaymentFailureEmail(ctx, tx, org, emails)
	}
	if kind == "transaction.completed" && d.Origin == "subscription_update" {
		if hasLine(c, d.Items) {
			return fundLineChange(ctx, tx, c, d)
		}
		return upgrade(ctx, tx, c, d)
	}
	eligible := d.Origin == "api" || d.Origin == "web" || d.Origin == "subscription_recurring"
	if kind == "transaction.completed" && (d.Subscription == "" || !eligible) {
		return nil
	}
	p, err := d.resolveItems(c)
	if err != nil {
		return err
	}
	if kind == "transaction.completed" {
		return grant(ctx, tx, d, p)
	}
	return syncSubscription(ctx, tx, kind == "subscription.created", d, p, c)
}
