package subscriptions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
)

func syncSubscription(ctx context.Context, tx pgx.Tx, created bool, d Data, p plans.Plan) error {
	if d.Updated.IsZero() || d.Current != nil && (d.Current.Start.IsZero() || !d.Current.End.After(d.Current.Start)) {
		return ErrInvalid
	}
	var org uuid.UUID
	if created {
		err := tx.QueryRow(ctx, `UPDATE billing_checkouts SET closed_at=coalesce(closed_at,now())
WHERE transaction_id=$1 AND price_id=$2 RETURNING organization_id`, d.Transaction, d.Items[0].Price.ID).Scan(&org)
		if err != nil {
			return err
		}
		if err = accounts.Bind(ctx, tx, org, d.Customer); err != nil {
			return err
		}
	} else {
		var err error
		org, err = owner(ctx, tx, d.ID, d.Customer)
		if err != nil {
			return err
		}
	}
	return save(ctx, tx, org, d, p)
}

func grant(ctx context.Context, tx pgx.Tx, d Data, p plans.Plan) error {
	if d.Status != "completed" || d.Subscription == "" {
		return ErrInvalid
	}
	org, err := owner(ctx, tx, d.Subscription, d.Customer)
	if err != nil {
		return err
	}
	var state, price string
	var period Period
	err = tx.QueryRow(ctx, `SELECT status,paddle_price_id,period_start,period_end FROM billing_subscriptions WHERE paddle_subscription_id=$1 AND period_end IS NOT NULL`, d.Subscription).Scan(&state, &price, &period.Start, &period.End)
	if err != nil {
		return err
	}
	if d.Origin != "subscription_recurring" {
		var linked bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM billing_checkouts WHERE transaction_id=$1 AND organization_id=$2 AND price_id=$3)`, d.ID, org, price).Scan(&linked)
		if err != nil {
			return err
		}
		if !linked {
			return ErrUnbound
		}
	}
	if d.Paid != nil {
		if d.Paid.End.Before(period.End) {
			return nil
		}
		if !d.Paid.Start.Equal(period.Start) || !d.Paid.End.Equal(period.End) {
			return ErrUnbound
		}
	} else if d.Origin == "subscription_recurring" || d.Updated.Before(period.Start) || !d.Updated.Before(period.End) {
		return ErrInvalid
	}
	if state != "active" || price != d.Items[0].Price.ID {
		return ErrUnbound
	}
	return wallet.Grant(ctx, tx, org, d.ID, d.Subscription, price, period.Start, period.End, p.MonthlyCreditMicros)
}
