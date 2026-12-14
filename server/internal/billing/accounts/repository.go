package accounts

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

var ErrConflict = errors.New("billing account already has a checkout, subscription or different customer")

// BeginCheckout serializes customer lookup and checkout creation for an organization.
func BeginCheckout(ctx context.Context, tx pgx.Tx, org uuid.UUID, price string) (uuid.UUID, *string, error) {
	customer, err := Ensure(ctx, tx, org)
	if err != nil {
		return uuid.Nil, nil, err
	}
	q := sqlc.New(tx)
	id, err := q.BeginBillingCheckout(ctx, sqlc.BeginBillingCheckoutParams{
		OrganizationID: org,
		PriceID:        price,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, customer, ErrConflict
	}
	return id, customer, err
}

func Bind(ctx context.Context, tx pgx.Tx, org uuid.UUID, customer string) error {
	_, err := sqlc.New(tx).BindBillingPaddleCustomer(ctx, sqlc.BindBillingPaddleCustomerParams{
		OrganizationID:   org,
		PaddleCustomerID: customer,
	})
	if err == pgx.ErrNoRows {
		return ErrConflict
	}
	return err
}

func Ensure(ctx context.Context, tx pgx.Tx, org uuid.UUID) (*string, error) {
	q := sqlc.New(tx)
	customer, err := q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	if err != nil {
		return nil, err
	}
	_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return customer, nil
}
