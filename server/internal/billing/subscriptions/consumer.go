package subscriptions

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func Consume(ctx context.Context, tx pgx.Tx, c *plans.Catalog, kind string, d Data) error {
	if kind == "transaction.canceled" {
		return sqlc.New(tx).CancelBillingCheckout(ctx, sqlc.CancelBillingCheckoutParams{TransactionID: d.ID})
	}
	if kind == "transaction.completed" && (d.Subscription == "" || (d.Origin != "api" && d.Origin != "web" && d.Origin != "subscription_recurring")) {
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
	return syncSubscription(ctx, tx, kind == "subscription.created", d, p)
}
