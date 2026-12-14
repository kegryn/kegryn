package webhooks

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func claim(ctx context.Context, tx pgx.Tx, e Event) (bool, error) {
	n, err := sqlc.New(tx).ClaimBillingPaddleEvent(ctx, sqlc.ClaimBillingPaddleEventParams{
		EventID:   e.ID,
		EventType: e.Type,
	})
	return n == 1, err
}
