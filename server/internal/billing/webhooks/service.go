package webhooks

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Service struct {
	Emails  *email.Service
	client  *paddle.Client
	db      *pgxpool.Pool
	catalog *plans.Catalog
}

func NewService(db *pgxpool.Pool, catalog *plans.Catalog, client *paddle.Client) *Service {
	return &Service{
		db:      db,
		catalog: catalog,
		client:  client,
	}
}

func (s *Service) Process(ctx context.Context, e Event) error {
	switch e.Type {
	case "subscription.created", "subscription.activated", "subscription.updated",
		"subscription.paused", "subscription.resumed", "subscription.canceled",
		"subscription.past_due", "subscription.trialing",
		"transaction.completed", "transaction.canceled", "transaction.payment_failed", "transaction.past_due",
		"adjustment.created", "adjustment.updated":
	default:
		return nil
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		inserted, err := sqlc.New(tx).ClaimBillingPaddleEvent(ctx, sqlc.ClaimBillingPaddleEventParams{
			EventID:   e.ID,
			EventType: e.Type,
		})
		if err != nil || inserted == 0 {
			return err
		}
		if e.Type == "adjustment.created" || e.Type == "adjustment.updated" {
			return adjust(ctx, tx, e)
		}
		if e.Data.Origin == "subscription_charge" && strings.HasPrefix(e.Type, "transaction.") {
			return s.recharge(ctx, tx, e)
		}
		if e.Type == "transaction.completed" && e.Data.Subscription == "" {
			return creditTopUp(ctx, tx, e.Data)
		}
		return subscriptions.Consume(ctx, tx, s.catalog, e.Type, e.Data, s.Emails)
	})
}
