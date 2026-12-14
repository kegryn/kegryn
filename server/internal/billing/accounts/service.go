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
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO billing_checkouts(organization_id,price_id)
SELECT $1,$2 WHERE NOT EXISTS(SELECT 1 FROM billing_subscriptions WHERE organization_id=$1 AND status<>'canceled')
ON CONFLICT DO NOTHING RETURNING id`, org, price).Scan(&id)
	if err == pgx.ErrNoRows {
		err = ErrConflict
	}
	return id, customer, err
}

func Bind(ctx context.Context, tx pgx.Tx, org uuid.UUID, customer string) error {
	tag, err := tx.Exec(ctx, `UPDATE billing_accounts SET paddle_customer_id=$2 WHERE organization_id=$1 AND (paddle_customer_id IS NULL OR paddle_customer_id=$2)`, org, customer)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return err
}
