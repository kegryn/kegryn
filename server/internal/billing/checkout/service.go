package checkout

import (
	"context"
	"errors"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func (s Service) Create(ctx context.Context, org uuid.UUID, req Request) (string, error) {
	m, err := s.Catalog.Mapping(req.Plan)
	if err != nil {
		return "", err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	id, customer, err := accounts.BeginCheckout(ctx, tx, org, m.PriceID)
	if errors.Is(err, accounts.ErrConflict) {
		prior, err := sqlc.New(tx).GetOpenBillingTransaction(ctx, sqlc.GetOpenBillingTransactionParams{OrganizationID: org, PriceID: m.PriceID})
		if err == pgx.ErrNoRows {
			return "", accounts.ErrConflict
		}
		if err != nil {
			return "", err
		}
		if err = tx.Commit(ctx); err != nil {
			return "", err
		}
		original, err := s.Provider.GetTransaction(ctx, &sdk.GetTransactionRequest{TransactionID: prior})
		if err != nil {
			return "", err
		}
		if original == nil || original.Checkout == nil || original.Checkout.URL == nil || !validURL(*original.Checkout.URL) || (original.Status != "draft" && original.Status != "ready") {
			return "", accounts.ErrConflict
		}
		return *original.Checkout.URL, nil
	}
	if err != nil {
		return "", err
	}
	item := sdk.NewCreateTransactionItemsTransactionItemFromCatalog(&sdk.TransactionItemFromCatalog{PriceID: m.PriceID, Quantity: 1})
	tr, err := s.Provider.CreateTransaction(ctx, &sdk.CreateTransactionRequest{CustomerID: customer, Items: []sdk.CreateTransactionItems{*item}})
	if err != nil {
		return "", err
	}
	if tr == nil || tr.ID == "" || tr.Checkout == nil || tr.Checkout.URL == nil || !validURL(*tr.Checkout.URL) {
		return "", errors.New("missing Paddle checkout URL")
	}
	err = sqlc.New(tx).SetBillingCheckoutTransaction(ctx, sqlc.SetBillingCheckoutTransactionParams{ID: id, TransactionID: tr.ID})
	if err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return *tr.Checkout.URL, nil
}
