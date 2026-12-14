package accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func BeginCheckout(ctx context.Context, tx pgx.Tx, org uuid.UUID, price string) (uuid.UUID, *string, error) {
	customer, err := ensure(ctx, tx, org)
	if err != nil {
		return uuid.Nil, nil, err
	}
	id, err := begin(ctx, tx, org, price)
	return id, customer, err
}
