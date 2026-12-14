package checkout

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func pendingTransaction(ctx context.Context, tx pgx.Tx, org uuid.UUID, price string) (string, error) {
	id, err := sqlc.New(tx).GetOpenBillingTransaction(ctx, sqlc.GetOpenBillingTransactionParams{
		OrganizationID: org,
		PriceID:        price,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", accounts.ErrConflict
	}
	return id, err
}

func bindTransaction(ctx context.Context, tx pgx.Tx, id uuid.UUID, transaction string) error {
	return sqlc.New(tx).SetBillingCheckoutTransaction(ctx, sqlc.SetBillingCheckoutTransactionParams{
		ID:            id,
		TransactionID: transaction,
	})
}
