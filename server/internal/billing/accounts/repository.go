package accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func ensure(ctx context.Context, tx pgx.Tx, org uuid.UUID) (*string, error) {
	q := sqlc.New(tx)
	customer, err := q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	if err != nil {
		return nil, err
	}
	_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
	if err == pgx.ErrNoRows {
		err = nil
	}
	return customer, err
}

func begin(ctx context.Context, tx pgx.Tx, org uuid.UUID, price string) (uuid.UUID, error) {
	id, err := sqlc.New(tx).BeginBillingCheckout(ctx, sqlc.BeginBillingCheckoutParams{
		OrganizationID: org,
		PriceID:        price,
	})
	if err == pgx.ErrNoRows {
		return uuid.Nil, ErrConflict
	}
	return id, err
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
