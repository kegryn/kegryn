package checkout

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Service struct {
	db      *pgxpool.Pool
	client  *paddle.Client
	catalog *plans.Catalog
}

func NewService(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog) *Service {
	return &Service{db: db, client: client, catalog: catalog}
}

func (s *Service) Create(ctx context.Context, org uuid.UUID, req Request) (string, error) {
	mapping, err := s.catalog.Mapping(req.Plan)
	if err != nil {
		return "", ErrInvalidPlan
	}
	price := mapping.PriceID
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	id, customer, err := accounts.BeginCheckout(ctx, tx, org, price)
	if errors.Is(err, accounts.ErrConflict) {
		prior, err := pendingTransaction(ctx, tx, org, price)
		if err != nil {
			return "", err
		}
		if err = tx.Commit(ctx); err != nil {
			return "", err
		}
		existing, err := s.client.ResumeCheckout(ctx, prior)
		if errors.Is(err, paddle.ErrCheckoutUnavailable) {
			return "", accounts.ErrConflict
		}
		return existing.URL, err
	}
	if err != nil {
		return "", err
	}

	created, err := s.client.CreateCheckout(ctx, customer, price)
	if err != nil {
		return "", err
	}
	if err = bindTransaction(ctx, tx, id, created.TransactionID); err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return created.URL, nil
}
