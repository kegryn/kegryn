package checkout

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Service struct {
	db      *pgxpool.Pool
	client  *paddle.Client
	catalog *plans.Catalog
}

func NewService(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog) *Service {
	return &Service{
		db:      db,
		client:  client,
		catalog: catalog,
	}
}

func (s *Service) Create(ctx context.Context, org uuid.UUID, req CheckoutRequest) (string, error) {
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
		return s.resume(ctx, tx, prior)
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

// The catalog price is a single non-recurring USD dollar.
func (s *Service) TopUp(ctx context.Context, org uuid.UUID, r TopUpRequest) (string, error) {
	if r.RequestID == uuid.Nil || r.AmountUSD < plans.MinimumTopUpMicros/1_000_000 ||
		r.AmountUSD > plans.MaximumTopUpUSD {
		return "", ErrInvalidTopUp
	}
	amount := r.AmountUSD * 1_000_000
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	customer, err := accounts.Ensure(ctx, tx, org)
	if err != nil {
		return "", err
	}
	q := sqlc.New(tx)
	prior, err := q.FindBillingTopup(ctx, sqlc.FindBillingTopupParams{
		OrganizationID: org,
		RequestID:      r.RequestID,
	})
	if err == nil {
		if prior.AmountMicros != amount || prior.CreditedAt.Valid {
			return "", accounts.ErrConflict
		}
		return s.resume(ctx, tx, prior.TransactionID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	mapping := s.catalog.TopUp
	created, err := s.client.CreateTransactionCheckout(ctx, customer, mapping.PriceID, int(r.AmountUSD))
	if err != nil {
		return "", err
	}
	err = q.CreateBillingTopup(ctx, sqlc.CreateBillingTopupParams{
		TransactionID:  created.TransactionID,
		OrganizationID: org,
		RequestID:      r.RequestID,
		AmountMicros:   amount,
		ProductID:      mapping.ProductID,
		PriceID:        mapping.PriceID,
	})
	if err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return created.URL, nil
}

func (s *Service) resume(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	existing, err := s.client.ResumeCheckout(ctx, id)
	if errors.Is(err, paddle.ErrCheckoutUnavailable) {
		return "", accounts.ErrConflict
	}
	return existing.URL, err
}
