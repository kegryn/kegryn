package subscriptions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func save(ctx context.Context, tx pgx.Tx, org uuid.UUID, d Data, p plans.Plan) (bool, error) {
	item := d.Items[0]
	params := sqlc.UpsertBillingSubscriptionParams{
		ExtraLines:           d.ExtraLines,
		OrganizationID:       org,
		PaddleSubscriptionID: d.ID,
		PaddlePriceID:        item.Price.ID,
		PaddleProductID:      item.Price.Product,
		Status:               d.Status,
		PlanCode:             string(p.Code),
		ProviderUpdatedAt:    pgconv.TimeToTimestamptz(d.Updated),
	}
	if d.Scheduled != nil {
		if d.Scheduled.At.IsZero() {
			return false, ErrInvalid
		}
		params.ScheduledAction = &d.Scheduled.Action
		params.ScheduledAt = pgconv.TimeToTimestamptz(d.Scheduled.At)
	}
	if d.Current != nil {
		params.PeriodStart = pgconv.TimeToTimestamptz(d.Current.Start)
		params.PeriodEnd = pgconv.TimeToTimestamptz(d.Current.End)
	}
	_, err := sqlc.New(tx).UpsertBillingSubscription(ctx, params)
	if err == pgx.ErrNoRows {
		// A stale event is safe to acknowledge only for the same organization.
		var existing sqlc.BillingSubscription
		existing, err = subscription(ctx, tx, d.ID)
		if err == nil && existing.OrganizationID != org {
			return false, ErrUnbound
		}
		return false, err
	}
	return err == nil, err
}

func owner(ctx context.Context, tx pgx.Tx, sub, customer string) (uuid.UUID, error) {
	org, err := sqlc.New(tx).LockBillingSubscriptionOwner(ctx, sqlc.LockBillingSubscriptionOwnerParams{
		SubscriptionID: sub,
		CustomerID:     customer,
	})
	if err == pgx.ErrNoRows {
		err = ErrUnbound
	}
	return org, err
}

func completeCheckout(ctx context.Context, tx pgx.Tx, d Data) (uuid.UUID, error) {
	return sqlc.New(tx).CompleteBillingCheckout(ctx, sqlc.CompleteBillingCheckoutParams{
		TransactionID: d.Transaction,
		PriceID:       d.Items[0].Price.ID,
	})
}

func subscription(ctx context.Context, tx pgx.Tx, id string) (sqlc.BillingSubscription, error) {
	return sqlc.New(tx).
		GetBillingSubscriptionByPaddleID(ctx, sqlc.GetBillingSubscriptionByPaddleIDParams{PaddleSubscriptionID: id})
}

func matchesCheckout(ctx context.Context, tx pgx.Tx, org uuid.UUID, id, price string) (bool, error) {
	return sqlc.New(tx).BillingCheckoutMatches(ctx, sqlc.BillingCheckoutMatchesParams{
		OrganizationID: org,
		TransactionID:  id,
		PriceID:        price,
	})
}

func cancelCheckout(ctx context.Context, tx pgx.Tx, id string) error {
	return sqlc.New(tx).CancelBillingCheckout(ctx, sqlc.CancelBillingCheckoutParams{TransactionID: id})
}
