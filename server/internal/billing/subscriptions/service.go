package subscriptions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func syncSubscription(ctx context.Context, tx pgx.Tx, created bool, d Data, p plans.Plan) error {
	if d.Updated.IsZero() || d.Current != nil && (d.Current.Start.IsZero() || !d.Current.End.After(d.Current.Start)) {
		return ErrInvalid
	}
	var org uuid.UUID
	if created {
		var err error
		org, err = sqlc.New(tx).CompleteBillingCheckout(ctx, sqlc.CompleteBillingCheckoutParams{TransactionID: d.Transaction, PriceID: d.Items[0].Price.ID})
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
	q := sqlc.New(tx)
	sub, err := q.GetBillingSubscriptionByPaddleID(ctx, sqlc.GetBillingSubscriptionByPaddleIDParams{PaddleSubscriptionID: d.Subscription})
	if err != nil {
		return err
	}
	if !sub.PeriodStart.Valid || !sub.PeriodEnd.Valid {
		return ErrUnbound
	}
	state, price := sub.Status, sub.PaddlePriceID
	period := Period{Start: sub.PeriodStart.Time, End: sub.PeriodEnd.Time}
	if d.Origin != "subscription_recurring" {
		linked, err := q.BillingCheckoutMatches(ctx, sqlc.BillingCheckoutMatchesParams{TransactionID: d.ID, OrganizationID: org, PriceID: price})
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
