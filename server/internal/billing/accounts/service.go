package accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func BeginCheckout(ctx context.Context, tx pgx.Tx, org uuid.UUID, price string) (uuid.UUID, *string, error) {
	customer, err := ensure(ctx, tx, org)
	if err != nil {
		return uuid.Nil, nil, err
	}
	id, err := sqlc.New(tx).BeginBillingCheckout(ctx, sqlc.BeginBillingCheckoutParams{OrganizationID: org, PriceID: price})
	if err == pgx.ErrNoRows {
		err = ErrConflict
	}
	return id, customer, err
}

func Bind(ctx context.Context, tx pgx.Tx, org uuid.UUID, customer string) error {
	_, err := sqlc.New(tx).BindBillingPaddleCustomer(ctx, sqlc.BindBillingPaddleCustomerParams{OrganizationID: org, PaddleCustomerID: customer})
	if err == pgx.ErrNoRows {
		return ErrConflict
	}
	return err
}
