package accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func ensure(ctx context.Context, tx pgx.Tx, org uuid.UUID) (*string, error) {
	var customer *string
	err := tx.QueryRow(ctx, `INSERT INTO billing_accounts(organization_id) VALUES ($1)
ON CONFLICT (organization_id) DO UPDATE SET organization_id=excluded.organization_id
RETURNING paddle_customer_id`, org).Scan(&customer)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO billing_credit_balances(organization_id) VALUES ($1) ON CONFLICT DO NOTHING", org)
	return customer, err
}
