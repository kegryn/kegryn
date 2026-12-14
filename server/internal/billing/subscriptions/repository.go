package subscriptions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func save(ctx context.Context, tx pgx.Tx, org uuid.UUID, d Data, p plans.Plan) error {
	item := d.Items[0]
	params := sqlc.UpsertBillingSubscriptionParams{OrganizationID: org, PaddleSubscriptionID: d.ID, PaddlePriceID: item.Price.ID, PaddleProductID: item.Price.Product, Status: d.Status, PlanCode: string(p.Code), ProviderUpdatedAt: pgtype.Timestamptz{Time: d.Updated, Valid: true}}
	if d.Current != nil {
		params.PeriodStart = pgtype.Timestamptz{Time: d.Current.Start, Valid: true}
		params.PeriodEnd = pgtype.Timestamptz{Time: d.Current.End, Valid: true}
	}
	_, err := sqlc.New(tx).UpsertBillingSubscription(ctx, params)
	if err == pgx.ErrNoRows {
		// A stale event is safe to acknowledge only for the same organization.
		var existing sqlc.BillingSubscription
		existing, err = sqlc.New(tx).GetBillingSubscriptionByPaddleID(ctx, sqlc.GetBillingSubscriptionByPaddleIDParams{PaddleSubscriptionID: d.ID})
		if err == nil && existing.OrganizationID != org {
			return ErrUnbound
		}
	}
	return err
}

func owner(ctx context.Context, tx pgx.Tx, sub, customer string) (uuid.UUID, error) {
	org, err := sqlc.New(tx).LockBillingSubscriptionOwner(ctx, sqlc.LockBillingSubscriptionOwnerParams{SubscriptionID: sub, CustomerID: customer})
	if err == pgx.ErrNoRows {
		err = ErrUnbound
	}
	return org, err
}
