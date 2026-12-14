package webhooks

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func claim(ctx context.Context, tx pgx.Tx, e Event) (bool, error) {
	tag, err := tx.Exec(ctx, "INSERT INTO billing_paddle_events(event_id,event_type) VALUES ($1,$2) ON CONFLICT DO NOTHING", e.ID, e.Type)
	return tag.RowsAffected() == 1, err
}
