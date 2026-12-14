package admission

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func ReleaseExpired(ctx context.Context, db sqlc.DBTX) error {
	_, err := db.Exec(ctx, "DELETE FROM billing_reservations WHERE expires_at<=now()")
	return err
}
