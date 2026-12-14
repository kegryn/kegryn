package webhooks

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
)

type Service struct {
	db      *pgxpool.Pool
	catalog *plans.Catalog
}

func NewService(db *pgxpool.Pool, catalog *plans.Catalog) *Service {
	return &Service{db: db, catalog: catalog}
}

func (s *Service) Process(ctx context.Context, e Event) error {
	switch e.Type {
	case "subscription.created", "subscription.activated", "subscription.updated",
		"subscription.paused", "subscription.resumed", "subscription.canceled",
		"subscription.past_due", "subscription.trialing",
		"transaction.completed", "transaction.canceled":
	default:
		return nil
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		fresh, err := claim(ctx, tx, e)
		if err != nil || !fresh {
			return err
		}
		return subscriptions.Consume(ctx, tx, s.catalog, e.Type, e.Data)
	})
}
